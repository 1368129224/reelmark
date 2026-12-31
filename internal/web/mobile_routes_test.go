// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"bytes"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/1368129224/reelmark/internal/auth"
	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/store"
)

func newComposedServer(t *testing.T, opts Options) (*httptest.Server, *http.Client) {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	_ = os.MkdirAll(src, 0o700)
	password, _ := auth.HashPassword("password123")
	cfg := config.Default()
	cfg.Auth.PasswordHash = password
	cfg.Scan.OnStart = false
	cfg.Sources = []config.Source{{ID: "main", Name: "主库", Path: src, Enabled: true}}
	cfg.Targets = []config.Target{{ID: "lib", Name: "整理库", Path: filepath.Join(dir, "organized"), Mode: "move", OnConflict: "rename", Template: config.DefaultTemplate}}
	cfg.Organize.DefaultTarget = "lib"
	cfgPath := filepath.Join(dir, "config.toml")
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	opts.ConfigPath = cfgPath
	opts.DataDir = dir
	opts.Version = "test"
	srv, err := New(opts, db, cfg)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	client := ts.Client()
	client.Jar = jar
	return ts, client
}

func loginClient(t *testing.T, base string, client *http.Client) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"username": "admin", "password": "password123"})
	resp, err := client.Post(base+"/api/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: %d", resp.StatusCode)
	}
}

func TestMobileRoutingPWAAndDecoupledModes(t *testing.T) {
	ts, client := newComposedServer(t, Options{})
	noRedirect := &http.Client{Jar: client.Jar, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	const mobileUA = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148"

	get := func(path, ua string, c *http.Client) *http.Response {
		t.Helper()
		req, _ := http.NewRequest("GET", ts.URL+path, nil)
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// Public PWA assets do not require login.
	anon := &http.Client{}
	for _, p := range []string{"/manifest.webmanifest", "/sw.js", "/icons/192.png", "/icons/maskable-512.png"} {
		r, err := anon.Get(ts.URL + p)
		if err != nil || r.StatusCode != 200 {
			t.Fatalf("public PWA resource %s failed: %v %v", p, r, err)
		}
		b, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if strings.Contains(p, ".png") {
			im, err := png.Decode(bytes.NewReader(b))
			if err != nil || (im.Bounds().Dx() != 192 && !strings.Contains(p, "512")) {
				t.Fatalf("invalid icon %s: %v", p, err)
			}
		}
	}
	rm, _ := anon.Get(ts.URL + "/manifest.webmanifest")
	mb, _ := io.ReadAll(rm.Body)
	_ = rm.Body.Close()
	if !strings.Contains(string(mb), "/m") || !strings.Contains(rm.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("bad manifest: %s", mb)
	}

	// Unauthenticated /m redirects to login preserving next=/m.
	r := get("/m", mobileUA, noRedirect)
	_ = r.Body.Close()
	if r.StatusCode != http.StatusFound || r.Header.Get("Location") != "/login?next=%2Fm" {
		t.Fatalf("unauth /m redirect: status=%d loc=%s", r.StatusCode, r.Header.Get("Location"))
	}

	loginClient(t, ts.URL, client)
	// Mobile page contains pure static HTML without Go template artifacts.
	rPage := get("/m", mobileUA, client)
	pb, _ := io.ReadAll(rPage.Body)
	_ = rPage.Body.Close()
	html := string(pb)
	if strings.Contains(html, "{{.Base}}") || strings.Index(html, `id="m-seen"`) < 0 || strings.Index(html, `id="m-seen"`) > strings.Index(html, `id="m-organize"`) {
		t.Fatalf("unexpected mobile html")
	}

	// Logged-in mobile root redirects to /m; desktop root redirects to /files.
	r = get("/", mobileUA, noRedirect)
	_ = r.Body.Close()
	if r.Header.Get("Location") != "/m" {
		t.Fatalf("mobile root location = %q", r.Header.Get("Location"))
	}
	r = get("/", "Mozilla/5.0 X11 Linux x86_64 Chrome/120.0", noRedirect)
	_ = r.Body.Close()
	if r.Header.Get("Location") != "/files" {
		t.Fatalf("desktop root location = %q", r.Header.Get("Location"))
	}

	// next allowlist: local pages only; external URLs never honored.
	for _, tc := range []struct{ query, ua, want string }{
		{"?next=/m", "Mozilla/5.0 X11", "/m"},
		{"?next=https://evil.example/", "Mozilla/5.0 X11", "/files"},
		{"?next=//evil.example", mobileUA, "/m"},
		{"", mobileUA, "/m"},
	} {
		r = get("/login"+tc.query, tc.ua, noRedirect)
		_ = r.Body.Close()
		if loc := r.Header.Get("Location"); loc != tc.want {
			t.Fatalf("GET /login%s -> %q, want %q", tc.query, loc, tc.want)
		}
	}
}

func TestAPIOnlyAndExternalWebDirModes(t *testing.T) {
	// 1) API-only mode: /healthz and /api/info work; HTML pages return 404.
	apiTS, _ := newComposedServer(t, Options{APIOnly: true})
	resp, err := http.Get(apiTS.URL + "/api/info")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("api-only /api/info failed: %v %v", err, resp)
	}
	_ = resp.Body.Close()
	for _, page := range []string{"/login", "/files", "/m", "/static/app.js"} {
		r, err := http.Get(apiTS.URL + page)
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Body.Close()
		if r.StatusCode != http.StatusNotFound {
			t.Fatalf("api-only %s = %d, want 404", page, r.StatusCode)
		}
	}

	// 2) External -web-dir mode serves custom frontend assets from disk.
	customWeb := t.TempDir()
	_ = os.MkdirAll(filepath.Join(customWeb, "static"), 0o700)
	_ = os.WriteFile(filepath.Join(customWeb, "login.html"), []byte("<!doctype html><h1>custom-web-dir</h1>"), 0o600)
	_ = os.WriteFile(filepath.Join(customWeb, "static", "marker.txt"), []byte("external-ok"), 0o600)

	extTS, _ := newComposedServer(t, Options{WebDir: customWeb})
	rLogin, err := http.Get(extTS.URL + "/login")
	if err != nil || rLogin.StatusCode != http.StatusOK {
		t.Fatalf("external login failed: %v %v", err, rLogin)
	}
	lb, _ := io.ReadAll(rLogin.Body)
	_ = rLogin.Body.Close()
	if !strings.Contains(string(lb), "custom-web-dir") {
		t.Fatalf("external login html = %q", string(lb))
	}
	rStatic, err := http.Get(extTS.URL + "/static/marker.txt")
	if err != nil || rStatic.StatusCode != http.StatusOK {
		t.Fatalf("external static failed: %v %v", err, rStatic)
	}
	sb, _ := io.ReadAll(rStatic.Body)
	_ = rStatic.Body.Close()
	if string(sb) != "external-ok" {
		t.Fatalf("external static body = %q", string(sb))
	}
}
