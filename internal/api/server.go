// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/1368129224/reelmark/docs"
	"github.com/1368129224/reelmark/internal/auth"
	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/organize"
	"github.com/1368129224/reelmark/internal/scan"
	"github.com/1368129224/reelmark/internal/store"
	"github.com/1368129224/reelmark/internal/transcode"
)

const (
	// APIVersion identifies the stable versioned REST contract (/api/v1/*).
	APIVersion = "v1"
	// SessionCookie is the HTTP cookie name used by browser sessions.
	SessionCookie   = "rm_session"
	defaultTokenTTL = 14 * 24 * time.Hour
	maxTokenTTLDays = 90
)

type Options struct {
	ConfigPath string
	DataDir    string
	Version    string
	CacheDir   string
}

// Server implements the headless Reelmark REST/SSE/streaming API with zero web-UI dependency.
type Server struct {
	mu             sync.RWMutex
	progressMu     sync.Mutex
	progressLast   map[int64]time.Time
	scanScheduleCh chan struct{}
	cfg            *config.Config
	opts           Options
	db             *store.Store
	auth           *auth.Authenticator
	scanner        *scan.Manager
	apiMux         *http.ServeMux
	log            *slog.Logger
	hub            *sseHub
	baseDir        string
	organizer      *organize.Engine
	ctx            context.Context
	cancel         context.CancelFunc
	transcoder     *transcode.Manager
}

func New(opts Options, db *store.Store, cfg *config.Config) (*Server, error) {
	if cfg == nil {
		c, err := config.Load(opts.ConfigPath)
		if err != nil {
			return nil, err
		}
		cfg = c
	}
	au, err := auth.New(filepath.Join(opts.DataDir, "sessions.key"))
	if err != nil {
		return nil, err
	}
	baseDir := filepath.Dir(opts.ConfigPath)
	if err := db.SyncSources(context.Background(), cfg.Sources, baseDir); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		ctx: ctx, cancel: cancel,
		cfg: cfg, opts: opts, db: db, auth: au, baseDir: baseDir,
		log:            slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})),
		hub:            newSSEHub(),
		apiMux:         http.NewServeMux(),
		progressLast:   map[int64]time.Time{},
		scanScheduleCh: make(chan struct{}, 1),
	}
	s.scanner = scan.NewManager(db, s.broadcast)
	s.scanner.SetContext(ctx)
	s.organizer = organize.New(db, opts.ConfigPath, s.Config, s.broadcast)
	s.organizer.Start(s.ctx)
	cacheDir := opts.CacheDir
	if cacheDir == "" {
		cacheDir = filepath.Join(opts.DataDir, "cache")
	}
	s.transcoder = transcode.New(db, cacheDir, s.Config, s.transcodeInput, s.broadcast)
	s.transcoder.Start(s.ctx)
	s.registerAPIRoutes()
	return s, nil
}

func (s *Server) Scanner() *scan.Manager { return s.scanner }
func (s *Server) DB() *store.Store       { return s.db }
func (s *Server) Close() {
	s.cancel()
	if s.organizer != nil {
		s.organizer.Wait()
	}
}
func (s *Server) Version() string        { return s.opts.Version }
func (s *Server) BaseURL() string        { return s.Config().Server.BaseURL }
func (s *Server) Logger() *slog.Logger   { return s.log }

func (s *Server) Config() *config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneConfig(s.cfg)
}

func (s *Server) SetConfig(input *config.Config) error {
	cfg := cloneConfig(input)
	cfg.Normalize()
	if errs := cfg.Validate(); len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	s.mu.Lock()
	prevInterval := ""
	if s.cfg != nil {
		prevInterval = s.cfg.Scan.Interval
	}
	s.cfg = cfg
	s.mu.Unlock()
	if prevInterval != cfg.Scan.Interval {
		select {
		case s.scanScheduleCh <- struct{}{}:
		default:
		}
	}
	return s.db.SyncSources(context.Background(), cfg.Sources, s.baseDir)
}

func (s *Server) SaveConfig(cfg *config.Config) error {
	if errs := cfg.Validate(); len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	cfg.Normalize()
	if err := config.Save(s.opts.ConfigPath, cfg); err != nil {
		return err
	}
	return s.SetConfig(cfg)
}

// Mount attaches /healthz, /api/* and /api/v1/* onto an existing ServeMux.
func (s *Server) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.opts.Version, "api_version": APIVersion})
	})
	mux.Handle("/api/", http.StripPrefix("/api", s.apiMux))
	mux.Handle("/api/v1/", http.StripPrefix("/api/v1", s.apiMux))
}

// Handler returns a standalone API-only HTTP handler (no web UI routes).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.Mount(mux)
	return s.WrapMiddleware(mux)
}

// WrapMiddleware applies security headers, CORS, slow-request logging, and optional BaseURL prefixing.
func (s *Server) WrapMiddleware(next http.Handler) http.Handler {
	base := s.Config().Server.BaseURL
	h := s.middleware(next)
	if base != "" {
		outer := http.NewServeMux()
		outer.Handle(base+"/", http.StripPrefix(base, h))
		outer.HandleFunc(base, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, base+"/", http.StatusMovedPermanently)
		})
		outer.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, base+"/", http.StatusTemporaryRedirect)
		})
		return outer
	}
	return h
}

func (s *Server) registerAPIRoutes() {
	// Public metadata & login
	s.apiMux.HandleFunc("GET /info", s.handleInfo)
	s.apiMux.HandleFunc("GET /openapi.yaml", s.handleOpenAPI)
	s.apiMux.Handle("POST /auth/login", s.checkOrigin(http.HandlerFunc(s.handleLogin)))

	// Auth management
	s.apiMux.Handle("POST /auth/logout", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleLogout))))
	s.apiMux.Handle("POST /auth/refresh", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleRefresh))))
	s.apiMux.Handle("GET /auth/me", s.requireAuth(http.HandlerFunc(s.handleMe)))
	s.apiMux.Handle("POST /auth/password", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handlePassword))))

	// Sources, scanning, browsing, tags & real-time events
	s.apiMux.Handle("GET /sources", s.requireAuth(http.HandlerFunc(s.handleSources)))
	s.apiMux.Handle("GET /tags", s.requireAuth(http.HandlerFunc(s.handleTags)))
	s.apiMux.Handle("POST /scan", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleScan))))
	s.apiMux.Handle("GET /scan/status", s.requireAuth(http.HandlerFunc(s.handleScanStatus)))
	s.apiMux.Handle("GET /events", s.requireAuth(http.HandlerFunc(s.handleEvents)))
	s.apiMux.Handle("GET /browse", s.requireAuth(http.HandlerFunc(s.handleBrowse)))

	// Media item operations, thumbnails & streaming
	s.apiMux.Handle("GET /media/{id}", s.requireAuth(http.HandlerFunc(s.handleMediaGet)))
	s.apiMux.Handle("GET /media/{id}/thumb", s.requireAuth(http.HandlerFunc(s.handleMediaThumb)))
	s.apiMux.Handle("GET /media/{id}/stream", s.requireAuth(http.HandlerFunc(s.handleStream)))
	s.apiMux.Handle("POST /media/{id}/rating", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleRating))))
	s.apiMux.Handle("POST /media/{id}/org-meta", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleOrgMeta))))
	s.apiMux.Handle("POST /media/{id}/watched", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleSetWatched))))
	s.apiMux.Handle("POST /media/{id}/progress", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleProgress))))
	s.apiMux.Handle("POST /media/{id}/duration", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleMediaDuration))))
	s.apiMux.Handle("POST /media/batch", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleBatch))))
	s.apiMux.Handle("DELETE /media/{id}", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleDeleteMedia))))
	s.apiMux.Handle("POST /media/{id}/transcode", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleTranscodeStart))))
	s.apiMux.Handle("GET /media/{id}/transcode", s.requireAuth(http.HandlerFunc(s.handleTranscodeStatus)))
	s.apiMux.Handle("GET /transcode/capabilities", s.requireAuth(http.HandlerFunc(s.handleTranscodeCapabilities)))
	s.apiMux.Handle("GET /media/{id}/hls/{profile}/index.m3u8", s.requireAuth(http.HandlerFunc(s.handleHLSPlaylist)))
	s.apiMux.Handle("GET /media/{id}/hls/{profile}/{segment}", s.requireAuth(http.HandlerFunc(s.handleHLSSegment)))
	s.apiMux.Handle("DELETE /media/{id}/hls/{profile}", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleHLSStop))))

	// Organize & directory management
	s.apiMux.Handle("GET /organize/preview", s.requireAuth(http.HandlerFunc(s.handleOrganizePreview)))
	s.apiMux.Handle("POST /organize/preview", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleOrganizePreview))))
	s.apiMux.Handle("POST /organize/run", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleOrganizeRun))))
	s.apiMux.Handle("GET /organize/batches", s.requireAuth(http.HandlerFunc(s.handleBatches)))
	s.apiMux.Handle("GET /organize/batches/{id}", s.requireAuth(http.HandlerFunc(s.handleBatchDetail)))
	s.apiMux.Handle("POST /organize/batches/{id}/undo", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleBatchUndo))))
	s.apiMux.Handle("GET /targets", s.requireAuth(http.HandlerFunc(s.handleTargets)))
	s.apiMux.Handle("GET /targets/{id}/subdirs", s.requireAuth(http.HandlerFunc(s.handleTargetSubdirs)))
	s.apiMux.Handle("POST /targets/{id}/mkdir", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleTargetMkdir))))
	s.apiMux.Handle("POST /dirs/browse", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleBrowseDirs))))
	s.apiMux.Handle("POST /dirs/mkdir", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleBrowseMkdir))))

	// Settings
	s.apiMux.Handle("GET /settings", s.requireAuth(http.HandlerFunc(s.handleSettingsGet)))
	s.apiMux.Handle("PUT /settings", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleSettingsPut))))
	s.apiMux.Handle("POST /settings/validate", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleSettingsValidate))))
	s.apiMux.Handle("POST /settings/preview-name", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handlePreviewName))))
	s.apiMux.Handle("POST /settings/test-paths", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleTestPaths))))
}

func (s *Server) handleInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":        "reelmark",
		"version":     s.opts.Version,
		"api_version": APIVersion,
		"auth":        []string{"cookie", "bearer"},
	})
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(docs.OpenAPI)
}

func isLongLivedStreamPath(p string) bool {
	return strings.HasSuffix(p, "/events") || strings.HasSuffix(p, "/stream") || strings.Contains(p, "/hls/") || strings.HasSuffix(p, "/thumb")
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		defer func() {
			if d := time.Since(started); d > time.Second && !isLongLivedStreamPath(r.URL.Path) {
				s.log.Warn("slow request", "method", r.Method, "path", r.URL.Path, "duration", d)
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		if s.applyCORS(w, r) {
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) originAllowedByCORS(origin string) bool {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if origin == "" {
		return false
	}
	for _, allowed := range s.Config().Server.CORSOrigins {
		if allowed == "*" || strings.EqualFold(allowed, origin) {
			return true
		}
	}
	return false
}

// applyCORS sets CORS headers when the request Origin matches server.cors_origins.
// Returns true when the request was a handled preflight OPTIONS request.
func (s *Server) applyCORS(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" || !s.originAllowedByCORS(origin) {
		return false
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Add("Vary", "Origin")
	w.Header().Set("Access-Control-Allow-Credentials", "true")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, HEAD, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Requested-With, Range")
	w.Header().Set("Access-Control-Expose-Headers", "Content-Range, Accept-Ranges, Content-Length, ETag, Content-Disposition")
	w.Header().Set("Access-Control-Max-Age", "86400")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	return false
}

func bearerToken(r *http.Request) string {
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(authz) < 7 || !strings.EqualFold(authz[:7], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(authz[7:])
}

func (s *Server) checkOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Explicit Bearer tokens are not ambient browser credentials, so CSRF origin checks do not apply.
		if bearerToken(r) != "" {
			next.ServeHTTP(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			sameHost := err == nil && strings.EqualFold(u.Host, r.Host)
			if !sameHost && !s.originAllowedByCORS(origin) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "跨源请求被拒绝"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authMethod(r *http.Request) (string, bool) {
	cfg := s.Config()
	if tok := bearerToken(r); tok != "" {
		if s.auth.Verify(tok, cfg.Auth.Username, cfg.Auth.PasswordHash) {
			return "bearer", true
		}
		return "", false
	}
	if c, err := r.Cookie(SessionCookie); err == nil {
		if s.auth.Verify(c.Value, cfg.Auth.Username, cfg.Auth.PasswordHash) {
			return "cookie", true
		}
	}
	// Allow ?token=<bearer> on read-only media/thumb/SSE endpoints for native <img>/<video>/EventSource tags.
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && isLongLivedStreamPath(r.URL.Path) {
		if qtok := strings.TrimSpace(r.URL.Query().Get("token")); qtok != "" {
			if s.auth.Verify(qtok, cfg.Auth.Username, cfg.Auth.PasswordHash) {
				return "bearer", true
			}
		}
	}
	return "", false
}

// Authenticated reports whether r carries a valid Bearer token or session cookie.
func (s *Server) Authenticated(r *http.Request) bool {
	_, ok := s.authMethod(r)
	return ok
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.Authenticated(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) clientIP(r *http.Request) string {
	if s.Config().Server.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return strings.TrimSpace(strings.Split(xff, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) issueSession(w http.ResponseWriter, r *http.Request, ttl time.Duration) (string, int64) {
	if ttl <= 0 {
		ttl = defaultTokenTTL
	}
	cfg := s.Config()
	tok, exp := s.auth.IssueWithExpiry(cfg.Auth.Username, cfg.Auth.PasswordHash, ttl)
	cookie := &http.Cookie{
		Name:     SessionCookie,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(ttl.Seconds()),
		Secure:   r.TLS != nil || strings.HasPrefix(r.Header.Get("X-Forwarded-Proto"), "https"),
	}
	if base := cfg.Server.BaseURL; base != "" {
		cookie.Path = base
	}
	http.SetCookie(w, cookie)
	return tok, exp
}

func (s *Server) setSession(w http.ResponseWriter, r *http.Request) {
	_, _ = s.issueSession(w, r, defaultTokenTTL)
}

func (s *Server) clearSession(w http.ResponseWriter) {
	pathVal := "/"
	if base := s.Config().Server.BaseURL; base != "" {
		pathVal = base
	}
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: pathVal, MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
