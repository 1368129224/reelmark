// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/1368129224/reelmark/internal/auth"
	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/organize"
	"github.com/1368129224/reelmark/internal/scan"
	"github.com/1368129224/reelmark/internal/store"
	"github.com/1368129224/reelmark/internal/transcode"
)

//go:embed templates/* static/*
var assets embed.FS

type Options struct {
	ConfigPath string
	DataDir    string
	Version    string
	CacheDir   string
}

type Server struct {
	mu           sync.RWMutex
	progressMu   sync.Mutex
	progressLast map[int64]time.Time
	cfg          *config.Config
	opts         Options
	db           *store.Store
	auth         *auth.Authenticator
	scanner      *scan.Manager
	templates    *template.Template
	mux          *http.ServeMux
	log          *slog.Logger
	hub          *sseHub
	baseDir      string
	organizer    *organize.Engine
	ctx          context.Context
	cancel       context.CancelFunc
	transcoder   *transcode.Manager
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
		log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})),
		hub: newSSEHub(), mux: http.NewServeMux(), progressLast: map[int64]time.Time{},
	}
	s.scanner = scan.NewManager(db, s.broadcast)
	s.organizer = organize.New(db, opts.ConfigPath, s.Config, s.broadcast)
	s.organizer.Start(s.ctx)
	cacheDir := opts.CacheDir
	if cacheDir == "" {
		cacheDir = filepath.Join(opts.DataDir, "cache")
	}
	s.transcoder = transcode.New(db, cacheDir, s.Config, s.transcodeInput, s.broadcast)
	s.transcoder.Start(s.ctx)
	t, err := template.New("reelmark").ParseFS(assets, "templates/*.html")
	if err != nil {
		return nil, err
	}
	s.templates = t
	s.routes()
	return s, nil
}

func (s *Server) Scanner() *scan.Manager { return s.scanner }
func (s *Server) DB() *store.Store       { return s.db }
func (s *Server) Close()                 { s.cancel() }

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
	s.cfg = cfg
	s.mu.Unlock()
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

func (s *Server) Handler() http.Handler {
	base := s.Config().Server.BaseURL
	var h http.Handler = s.mux
	h = s.middleware(h)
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

func (s *Server) u(path string) string {
	return s.Config().Server.BaseURL + path
}

func (s *Server) routes() {
	staticHandler := http.StripPrefix("/static/", http.FileServerFS(mustSubFS(assets, "static")))
	s.mux.Handle("GET /static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Static JS/CSS must revalidate so deploys never pair new HTML with stale cached scripts.
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		staticHandler.ServeHTTP(w, r)
	}))
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "version": s.opts.Version})
	})
	s.mux.HandleFunc("GET /login", s.handleLoginPage)
	s.mux.Handle("POST /api/auth/login", s.checkOrigin(http.HandlerFunc(s.handleLogin)))
	s.mux.Handle("GET /manifest.webmanifest", http.HandlerFunc(s.handleManifest))
	s.mux.Handle("GET /sw.js", http.HandlerFunc(s.handleServiceWorker))
	s.mux.Handle("GET /icons/", http.HandlerFunc(s.handleIcon))
	s.mux.Handle("GET /favicon.ico", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, s.u("/icons/192.png"), http.StatusFound)
	}))

	s.mux.Handle("POST /api/auth/logout", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleLogout))))
	s.mux.Handle("GET /api/auth/me", s.requireAuth(http.HandlerFunc(s.handleMe)))
	s.mux.Handle("POST /api/auth/password", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handlePassword))))

	s.mux.Handle("GET /api/sources", s.requireAuth(http.HandlerFunc(s.handleSources)))
	s.mux.Handle("POST /api/scan", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleScan))))
	s.mux.Handle("GET /api/scan/status", s.requireAuth(http.HandlerFunc(s.handleScanStatus)))
	s.mux.Handle("GET /api/events", s.requireAuth(http.HandlerFunc(s.handleEvents)))
	s.mux.Handle("GET /api/browse", s.requireAuth(http.HandlerFunc(s.handleBrowse)))
	s.mux.Handle("GET /api/media/{id}", s.requireAuth(http.HandlerFunc(s.handleMediaGet)))
	s.mux.Handle("GET /api/media/{id}/stream", s.requireAuth(http.HandlerFunc(s.handleStream)))
	s.mux.Handle("POST /api/media/{id}/rating", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleRating))))
	s.mux.Handle("POST /api/media/{id}/org-meta", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleOrgMeta))))
	s.mux.Handle("POST /api/media/{id}/watched", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleSetWatched))))
	s.mux.Handle("POST /api/media/{id}/progress", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleProgress))))
	s.mux.Handle("POST /api/media/{id}/duration", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleMediaDuration))))
	s.mux.Handle("POST /api/media/batch", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleBatch))))
	s.mux.Handle("DELETE /api/media/{id}", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleDeleteMedia))))
	s.mux.Handle("GET /api/organize/preview", s.requireAuth(http.HandlerFunc(s.handleOrganizePreview)))
	s.mux.Handle("POST /api/organize/preview", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleOrganizePreview))))
	s.mux.Handle("POST /api/organize/run", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleOrganizeRun))))
	s.mux.Handle("GET /api/organize/batches", s.requireAuth(http.HandlerFunc(s.handleBatches)))
	s.mux.Handle("GET /api/organize/batches/{id}", s.requireAuth(http.HandlerFunc(s.handleBatchDetail)))
	s.mux.Handle("POST /api/organize/batches/{id}/undo", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleBatchUndo))))
	s.mux.Handle("GET /api/targets", s.requireAuth(http.HandlerFunc(s.handleTargets)))
	s.mux.Handle("POST /api/dirs/browse", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleBrowseDirs))))
	s.mux.Handle("POST /api/dirs/mkdir", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleBrowseMkdir))))
	s.mux.Handle("GET /api/targets/{id}/subdirs", s.requireAuth(http.HandlerFunc(s.handleTargetSubdirs)))
	s.mux.Handle("POST /api/targets/{id}/mkdir", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleTargetMkdir))))
	s.mux.Handle("GET /organize", s.authPage(http.HandlerFunc(s.handleOrganizePage)))
	s.mux.Handle("GET /api/settings", s.requireAuth(http.HandlerFunc(s.handleSettingsGet)))
	s.mux.Handle("PUT /api/settings", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleSettingsPut))))
	s.mux.Handle("POST /api/settings/validate", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleSettingsValidate))))
	s.mux.Handle("POST /api/settings/preview-name", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handlePreviewName))))
	s.mux.Handle("POST /api/settings/test-paths", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleTestPaths))))
	s.mux.Handle("GET /settings", s.authPage(http.HandlerFunc(s.handleSettingsPage)))
	s.mux.Handle("POST /api/media/{id}/transcode", s.requireAuth(s.checkOrigin(http.HandlerFunc(s.handleTranscodeStart))))
	s.mux.Handle("GET /api/media/{id}/transcode", s.requireAuth(http.HandlerFunc(s.handleTranscodeStatus)))
	s.mux.Handle("GET /m", s.authPage(http.HandlerFunc(s.handleMobilePage)))

	s.mux.Handle("GET /{$}", s.authPage(http.HandlerFunc(s.handleRootPage)))
	s.mux.Handle("GET /files", s.authPage(http.HandlerFunc(s.handleFilesPage)))
}

func mustSubFS(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		defer func() {
			if d := time.Since(started); d > time.Second {
				s.log.Warn("slow request", "method", r.Method, "path", r.URL.Path, "duration", d)
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) checkOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !strings.EqualFold(u.Host, r.Host) {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "跨源请求被拒绝"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

const sessionCookie = "rm_session"

func (s *Server) currentUser(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	cfg := s.Config()
	return s.auth.Verify(c.Value, cfg.Auth.Username, cfg.Auth.PasswordHash)
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.currentUser(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authPage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.currentUser(r) {
			http.Redirect(w, r, s.u("/login")+"?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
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

func (s *Server) setSession(w http.ResponseWriter, r *http.Request) {
	cfg := s.Config()
	cookie := &http.Cookie{
		Name: sessionCookie, Value: s.auth.Issue(cfg.Auth.Username, cfg.Auth.PasswordHash, 14*24*time.Hour),
		Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: r.TLS != nil || strings.HasPrefix(r.Header.Get("X-Forwarded-Proto"), "https"),
	}
	if base := cfg.Server.BaseURL; base != "" {
		cookie.Path = base
	}
	http.SetCookie(w, cookie)
}

func (s *Server) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func (s *Server) render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := s.templates.ExecuteTemplate(w, name, data); err != nil {
		s.log.Error("template render failed", "template", name, "error", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
