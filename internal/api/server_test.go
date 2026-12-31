// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/1368129224/reelmark/internal/auth"
	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/store"
)

type testEnv struct {
	srv    *Server
	base   string
	client *http.Client
	cfgDir string
}

func newTestServer(t *testing.T, src string) *testEnv {
	t.Helper()
	dir := t.TempDir()
	password, _ := auth.HashPassword("password123")
	cfg := config.Default()
	cfg.Auth.PasswordHash = password
	cfg.Scan.OnStart = false
	cfg.Sources = []config.Source{{ID: "main", Name: "主库", Path: src, Enabled: true}}
	cfg.Targets = []config.Target{{
		ID: "lib", Name: "整理库", Path: filepath.Join(dir, "organized"), Mode: "move",
		OnConflict: "rename", Template: config.DefaultTemplate,
	}}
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
	srv, err := New(Options{ConfigPath: cfgPath, DataDir: dir, Version: "test"}, db, cfg)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	client := ts.Client()
	client.Jar = jar
	return &testEnv{srv: srv, base: ts.URL, client: client, cfgDir: dir}
}

func (e *testEnv) do(method, path string, body any) (*http.Response, map[string]any) {
	var rdr *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, e.base+path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.client.Do(req)
	if err != nil {
		panic(err)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	_ = resp.Body.Close()
	return resp, out
}

func (e *testEnv) login(t *testing.T) {
	t.Helper()
	resp, out := e.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "password123"})
	if resp.StatusCode != 200 || out["ok"] != true {
		t.Fatalf("login failed: %d %#v", resp.StatusCode, out)
	}
}

func TestLoginScanAndAuthBoundary(t *testing.T) {
	src := t.TempDir()
	_ = os.WriteFile(filepath.Join(src, "a.mp4"), []byte("0123456789"), 0o600)
	e := newTestServer(t, src)

	if resp, _ := e.do("GET", "/api/sources", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /api/sources = %d", resp.StatusCode)
	}
	if resp, _ := e.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "wrong"}); resp.StatusCode != 401 {
		t.Fatalf("wrong password status = %d", resp.StatusCode)
	}
	e.login(t)
	if resp, _ := e.do("POST", "/api/scan", map[string]any{"source": "main"}); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("scan status = %d", resp.StatusCode)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && e.srv.scanner.Status().Running {
		time.Sleep(20 * time.Millisecond)
	}
	resp, out := e.do("GET", "/api/browse?source=main", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("browse status %d: %#v", resp.StatusCode, out)
	}
	b, _ := json.Marshal(out)
	var parsed struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
		Total int `json:"total"`
	}
	_ = json.Unmarshal(b, &parsed)
	if parsed.Total != 1 || len(parsed.Items) != 1 || parsed.Items[0].Name != "a.mp4" {
		t.Fatalf("unexpected browse result: %#v", parsed)
	}
}
