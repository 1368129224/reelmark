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
	"os"
	"strings"
	"testing"
)

func TestSettingsHotReloadPasswordAndPWA(t *testing.T) {
	e := newTestServer(t, t.TempDir())
	e.login(t)

	// Public PWA resources must not require login.
	anon := &http.Client{}
	for _, path := range []string{"/manifest.webmanifest", "/sw.js", "/icons/192.png", "/icons/maskable-512.png"} {
		r, err := anon.Get(e.base + path)
		if err != nil || r.StatusCode != 200 {
			t.Fatalf("public PWA resource %s failed: %v %v", path, r, err)
		}
		b, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if strings.Contains(path, ".png") {
			im, err := png.Decode(bytes.NewReader(b))
			if err != nil || im.Bounds().Dx() != 192 && !strings.Contains(path, "512") {
				t.Fatalf("invalid icon %s: %v", path, err)
			}
		}
	}
	// Manifest start_url and MIME sanity.
	rm, _ := anon.Get(e.base + "/manifest.webmanifest")
	mb, _ := io.ReadAll(rm.Body)
	_ = rm.Body.Close()
	if !strings.Contains(string(mb), "/m") || !strings.Contains(rm.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("bad manifest: %s", mb)
	}

	// Valid settings update persists to TOML, keeps comments and hot-reloads config.
	body := map[string]any{
		"playback": map[string]any{"watched_threshold": 0.75, "save_progress": true, "reset_progress_on_unwatch": true},
		"ui":       map[string]any{"confirm_delete": false, "theme": "dark"},
	}
	r, out := e.do("PUT", "/api/settings", body)
	if r.StatusCode != 200 || out["reloaded"] != true {
		t.Fatalf("settings update failed: %d %#v", r.StatusCode, out)
	}
	if got := e.srv.Config().Playback.WatchedThreshold; got != 0.75 {
		t.Fatalf("hot reload threshold = %f", got)
	}
	b, _ := os.ReadFile(e.srv.opts.ConfigPath)
	if !strings.Contains(string(b), "# reelmark configuration") || !strings.Contains(string(b), "watched_threshold = 0.75") {
		t.Fatalf("config write lost comments or value:\n%s", b)
	}

	// Invalid template rejected and config file unchanged.
	before := append([]byte{}, b...)
	rBad, _ := e.do("PUT", "/api/settings", map[string]any{"targets": []map[string]any{{"id": "bad", "name": "bad", "path": t.TempDir(), "mode": "move", "on_conflict": "rename", "template": "{{ .NoSuchVar }}"}}})
	if rBad.StatusCode != 400 {
		t.Fatalf("unknown template field should be rejected: %d", rBad.StatusCode)
	}
	bAfter, _ := os.ReadFile(e.srv.opts.ConfigPath)
	if !bytes.Equal(before, bAfter) {
		t.Fatal("invalid settings wrote config file")
	}

	// Target mkdir validation.
	srcDir := t.TempDir()
	_ = srcDir
	rM, _ := e.do("POST", "/api/targets/lib/mkdir", map[string]any{"subdir": "2024/精选"})
	if rM.StatusCode != 200 {
		t.Fatalf("mkdir failed: %d", rM.StatusCode)
	}
	rM2, _ := e.do("POST", "/api/targets/lib/mkdir", map[string]any{"subdir": "../escape"})
	if rM2.StatusCode != 400 {
		t.Fatalf("mkdir traversal status %d", rM2.StatusCode)
	}

	// Mobile page exists and has the required controls in order.
	rPage, err := e.client.Get(e.base + "/m")
	if err != nil || rPage.StatusCode != 200 {
		t.Fatalf("mobile page status: %v", err)
	}
	pb, _ := io.ReadAll(rPage.Body)
	_ = rPage.Body.Close()
	html := string(pb)
	iSeen, iOrg := strings.Index(html, `id="m-seen"`), strings.Index(html, `id="m-organize"`)
	if iSeen < 0 || iOrg < 0 || iSeen > iOrg {
		t.Fatalf("mobile buttons missing or wrong order: %d %d", iSeen, iOrg)
	}
	// Unauthenticated /m redirects.
	rAnonM, err := anon.Get(e.base + "/m")
	if err != nil {
		t.Fatal(err)
	}
	_ = rAnonM.Body.Close()
	if rAnonM.StatusCode == 200 && strings.Contains(rAnonM.Header.Get("Content-Type"), "text/html") {
		// anon followed redirect to /login (200); verify URL
		if !strings.HasSuffix(rAnonM.Request.URL.Path, "/login") {
			t.Fatalf("unauth /m did not redirect: %s", rAnonM.Request.URL.Path)
		}
	}

	// Password change invalidates sessions holding previous cookie.
	cookies := e.client.Jar.Cookies(mustURL(t, e.base))
	var oldCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == sessionCookie {
			oldCookie = c
		}
	}
	if oldCookie == nil {
		t.Fatal("missing session cookie")
	}
	rWrong, _ := e.do("POST", "/api/auth/password", map[string]any{"old": "wrong-old", "new": "new-password-456"})
	if rWrong.StatusCode != 400 {
		t.Fatalf("wrong old password status %d", rWrong.StatusCode)
	}
	rPass, _ := e.do("POST", "/api/auth/password", map[string]any{"old": "password123", "new": "new-password-456"})
	if rPass.StatusCode != 200 {
		t.Fatalf("password change failed: %d", rPass.StatusCode)
	}
	jar2, _ := cookiejar.New(nil)
	fresh := &http.Client{Jar: jar2}
	reqOld, _ := http.NewRequest("GET", e.base+"/api/sources", nil)
	reqOld.AddCookie(oldCookie)
	respOld, _ := fresh.Do(reqOld)
	_ = respOld.Body.Close()
	if respOld.StatusCode != 401 {
		t.Fatalf("old session still valid after password change: %d", respOld.StatusCode)
	}
	// New password works via JSON.
	payload, _ := json.Marshal(map[string]any{"username": "admin", "password": "new-password-456"})
	respNew, _ := fresh.Post(e.base+"/api/auth/login", "application/json", bytes.NewReader(payload))
	_ = respNew.Body.Close()
	if respNew.StatusCode != 200 {
		t.Fatalf("login with new password failed: %d", respNew.StatusCode)
	}
}
