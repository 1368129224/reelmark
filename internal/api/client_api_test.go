// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAndroidBearerV1AndCORS exercises the headless API contract used by native mobile
// apps (Android/Kotlin) and independently hosted frontends without relying on cookies.
func TestAndroidBearerV1AndCORS(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o700); err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte("0123456789abcdef"), 128) // 2048 bytes
	if err := os.WriteFile(filepath.Join(src, "sample.mp4"), payload, 0o600); err != nil {
		t.Fatal(err)
	}
	e := newTestServer(t, src)

	// Enable CORS for an external frontend origin.
	cfg := e.srv.Config()
	cfg.Server.CORSOrigins = []string{"http://localhost:5173"}
	if err := e.srv.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}

	// Cookie-less HTTP client (mimics OkHttp / Retrofit on Android).
	app := &http.Client{}
	doJSON := func(method, path, token string, body any, extraHeaders map[string]string) (*http.Response, map[string]any) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, e.base+path, rdr)
		if err != nil {
			t.Fatal(err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		for k, v := range extraHeaders {
			req.Header.Set(k, v)
		}
		resp, err := app.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		_ = resp.Body.Close()
		return resp, out
	}

	// 1) Public discovery & OpenAPI spec endpoints work without auth on both /api and /api/v1.
	for _, p := range []string{"/api/info", "/api/v1/info"} {
		resp, out := doJSON("GET", p, "", nil, nil)
		if resp.StatusCode != 200 || out["api_version"] != "v1" {
			t.Fatalf("%s -> %d %#v", p, resp.StatusCode, out)
		}
	}
	specResp, err := app.Get(e.base + "/api/v1/openapi.yaml")
	if err != nil || specResp.StatusCode != 200 {
		t.Fatalf("openapi.yaml failed: %v %v", err, specResp)
	}
	specBody, _ := io.ReadAll(specResp.Body)
	_ = specResp.Body.Close()
	if !strings.Contains(string(specBody), "openapi: 3.0") {
		t.Fatalf("unexpected openapi spec: %s", string(specBody))
	}

	// 2) Login via /api/v1/auth/login returns a Bearer token with custom ttl_days.
	resp, loginOut := doJSON("POST", "/api/v1/auth/login", "", map[string]any{
		"username": "admin", "password": "password123", "ttl_days": 30,
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("v1 login failed: %d %#v", resp.StatusCode, loginOut)
	}
	tok, _ := loginOut["token"].(string)
	if tok == "" || loginOut["token_type"] != "Bearer" {
		t.Fatalf("missing bearer token in login response: %#v", loginOut)
	}
	if exp, ok := loginOut["expires_at"].(float64); !ok || int64(exp) < time.Now().Add(25*24*time.Hour).Unix() {
		t.Fatalf("unexpected expires_at: %#v", loginOut["expires_at"])
	}

	// 3) /api/v1/auth/me reports auth_method="bearer" and server capabilities.
	resp, me := doJSON("GET", "/api/v1/auth/me", tok, nil, nil)
	if resp.StatusCode != 200 || me["auth_method"] != "bearer" || me["username"] != "admin" {
		t.Fatalf("v1 me failed: %d %#v", resp.StatusCode, me)
	}

	// 4) Trigger scan, browse, HEAD stream and Range stream using Bearer token only.
	resp, _ = doJSON("POST", "/api/v1/scan", tok, map[string]any{"source": "main"}, nil)
	if resp.StatusCode != 202 {
		t.Fatalf("v1 scan = %d", resp.StatusCode)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && e.srv.scanner.Status().Running {
		time.Sleep(20 * time.Millisecond)
	}
	resp, browse := doJSON("GET", "/api/v1/browse?source=main", tok, nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("v1 browse = %d", resp.StatusCode)
	}
	items, _ := browse["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 media item, got %#v", browse)
	}
	id := int64(items[0].(map[string]any)["id"].(float64))

	// HEAD /stream (ExoPlayer/Media3 probe)
	headReq, _ := http.NewRequest("HEAD", e.base+"/api/v1/media/"+itoa(id)+"/stream", nil)
	headReq.Header.Set("Authorization", "Bearer "+tok)
	headResp, err := app.Do(headReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = headResp.Body.Close()
	if headResp.StatusCode != 200 || headResp.Header.Get("Accept-Ranges") != "bytes" || headResp.ContentLength != int64(len(payload)) {
		t.Fatalf("HEAD stream failed: status=%d ranges=%q len=%d", headResp.StatusCode, headResp.Header.Get("Accept-Ranges"), headResp.ContentLength)
	}

	// GET Range /stream
	rangeReq, _ := http.NewRequest("GET", e.base+"/api/v1/media/"+itoa(id)+"/stream", nil)
	rangeReq.Header.Set("Authorization", "Bearer "+tok)
	rangeReq.Header.Set("Range", "bytes=0-63")
	rangeResp, err := app.Do(rangeReq)
	if err != nil {
		t.Fatal(err)
	}
	chunk, _ := io.ReadAll(rangeResp.Body)
	_ = rangeResp.Body.Close()
	if rangeResp.StatusCode != http.StatusPartialContent || len(chunk) != 64 {
		t.Fatalf("Range stream failed: status=%d bytes=%d", rangeResp.StatusCode, len(chunk))
	}

	// 5) Refresh token returns a valid new Bearer token.
	resp, refOut := doJSON("POST", "/api/v1/auth/refresh", tok, map[string]any{"ttl_days": 7}, nil)
	refTok, _ := refOut["token"].(string)
	if resp.StatusCode != 200 || refTok == "" {
		t.Fatalf("refresh failed: %d %#v", resp.StatusCode, refOut)
	}

	// 6) CORS preflight for whitelisted origin returns 204 and allows Authorization header.
	optReq, _ := http.NewRequest("OPTIONS", e.base+"/api/v1/browse", nil)
	optReq.Header.Set("Origin", "http://localhost:5173")
	optResp, err := app.Do(optReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = optResp.Body.Close()
	if optResp.StatusCode != http.StatusNoContent || optResp.Header.Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("CORS preflight failed: status=%d acao=%q", optResp.StatusCode, optResp.Header.Get("Access-Control-Allow-Origin"))
	}

	// Unlisted Origin without Bearer is rejected (403); with Bearer is allowed.
	resp, _ = doJSON("POST", "/api/v1/auth/login", "", map[string]any{"username": "admin", "password": "password123"}, map[string]string{"Origin": "https://evil.example"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("unlisted origin login should be 403, got %d", resp.StatusCode)
	}
	resp, _ = doJSON("POST", "/api/v1/media/"+itoa(id)+"/rating", refTok, map[string]any{"stars": 5}, map[string]string{"Origin": "http://localhost:5173"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CORS + Bearer rating failed: %d", resp.StatusCode)
	}

	// 7) Password change invalidates old Bearer token and issues a working replacement token.
	resp, passOut := doJSON("POST", "/api/v1/auth/password", refTok, map[string]any{"old": "password123", "new": "android-pass-999"}, nil)
	newTok, _ := passOut["token"].(string)
	if resp.StatusCode != 200 || newTok == "" {
		t.Fatalf("password change failed: %d %#v", resp.StatusCode, passOut)
	}
	resp, _ = doJSON("GET", "/api/v1/sources", refTok, nil, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old bearer token should be 401 after password change, got %d", resp.StatusCode)
	}
	resp, _ = doJSON("GET", "/api/v1/sources", newTok, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("new bearer token failed: %d", resp.StatusCode)
	}
}
