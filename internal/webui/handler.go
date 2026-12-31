// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package webui

import (
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strings"

	webassets "github.com/1368129224/reelmark/web"
)

// AuthChecker is the minimal boundary between the static Web UI host and the backend API.
type AuthChecker interface {
	Authenticated(r *http.Request) bool
	BaseURL() string
}

// Options configures how the static Web frontend is served.
type Options struct {
	// Dir optionally loads frontend assets from disk instead of the embedded web/ bundle.
	Dir string
	// FS overrides the asset filesystem directly (mainly for tests).
	FS fs.FS
}

// Handler serves the standalone static HTML/CSS/JS Web frontend and PWA assets.
// It has zero dependency on database, business logic, or Go html/template rendering.
type Handler struct {
	auth AuthChecker
	fsys fs.FS
}

func New(auth AuthChecker, opts Options) (*Handler, error) {
	var fsys fs.FS
	switch {
	case opts.FS != nil:
		fsys = opts.FS
	case strings.TrimSpace(opts.Dir) != "":
		fsys = os.DirFS(opts.Dir)
	default:
		fsys = webassets.FS
	}
	return &Handler{auth: auth, fsys: fsys}, nil
}

func (h *Handler) u(path string) string {
	return h.auth.BaseURL() + path
}

// Mount attaches static Web UI and PWA routes onto mux.
func (h *Handler) Mount(mux *http.ServeMux) {
	staticSub, err := fs.Sub(h.fsys, "static")
	if err != nil {
		panic(err)
	}
	staticHandler := http.StripPrefix("/static/", http.FileServerFS(staticSub))
	mux.Handle("GET /static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Static JS/CSS must revalidate so deploys never pair new HTML with stale cached scripts.
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		staticHandler.ServeHTTP(w, r)
	}))

	mux.HandleFunc("GET /login", h.handleLoginPage)
	mux.HandleFunc("GET /manifest.webmanifest", h.handleManifest)
	mux.HandleFunc("GET /sw.js", h.handleServiceWorker)
	mux.HandleFunc("GET /icons/", h.handleIcon)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, h.u("/icons/192.png"), http.StatusFound)
	})

	mux.Handle("GET /{$}", h.authPage(http.HandlerFunc(h.handleRootPage)))
	mux.Handle("GET /files", h.authPage(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { h.serveHTML(w, "files.html") })))
	mux.Handle("GET /organize", h.authPage(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { h.serveHTML(w, "organize.html") })))
	mux.Handle("GET /settings", h.authPage(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { h.serveHTML(w, "settings.html") })))
	mux.Handle("GET /m", h.authPage(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { h.serveHTML(w, "mobile.html") })))
}

func isMobileUA(r *http.Request) bool {
	ua := strings.ToLower(r.UserAgent())
	return strings.Contains(ua, "mobi") || strings.Contains(ua, "iphone") || strings.Contains(ua, "android")
}

// SafeLoginNext returns a validated local path (with base prefix) for post-login navigation.
func (h *Handler) SafeLoginNext(r *http.Request) string {
	switch strings.TrimSpace(r.URL.Query().Get("next")) {
	case "/m":
		return h.u("/m")
	case "/files":
		return h.u("/files")
	case "/settings":
		return h.u("/settings")
	case "/organize":
		return h.u("/organize")
	case "/":
		if isMobileUA(r) {
			return h.u("/m")
		}
		return h.u("/files")
	}
	if isMobileUA(r) {
		return h.u("/m")
	}
	return h.u("/files")
}

func (h *Handler) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if h.auth.Authenticated(r) {
		http.Redirect(w, r, h.SafeLoginNext(r), http.StatusFound)
		return
	}
	h.serveHTML(w, "login.html")
}

func (h *Handler) handleRootPage(w http.ResponseWriter, r *http.Request) {
	if isMobileUA(r) {
		http.Redirect(w, r, h.u("/m"), http.StatusFound)
		return
	}
	http.Redirect(w, r, h.u("/files"), http.StatusFound)
}

func (h *Handler) authPage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.auth.Authenticated(r) {
			http.Redirect(w, r, h.u("/login")+"?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) serveHTML(w http.ResponseWriter, name string) {
	f, err := h.fsys.Open(name)
	if err != nil {
		http.Error(w, "page not found", http.StatusNotFound)
		return
	}
	defer func() { _ = f.Close() }()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}
