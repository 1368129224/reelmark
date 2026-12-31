// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"testing"
)

func TestSettingsHotReloadAndPasswordInvalidation(t *testing.T) {
	e := newTestServer(t, t.TempDir())
	e.login(t)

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
	rM, _ := e.do("POST", "/api/targets/lib/mkdir", map[string]any{"subdir": "2024/精选"})
	if rM.StatusCode != 200 {
		t.Fatalf("mkdir failed: %d", rM.StatusCode)
	}
	rM2, _ := e.do("POST", "/api/targets/lib/mkdir", map[string]any{"subdir": "../escape"})
	if rM2.StatusCode != 400 {
		t.Fatalf("mkdir traversal status %d", rM2.StatusCode)
	}

	// Password change invalidates sessions holding previous cookie.
	cookies := e.client.Jar.Cookies(mustURL(t, e.base))
	var oldCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == SessionCookie {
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
	rPass, passOut := e.do("POST", "/api/auth/password", map[string]any{"old": "password123", "new": "new-password-456"})
	if rPass.StatusCode != 200 || passOut["token"] == "" {
		t.Fatalf("password change failed: %d %#v", rPass.StatusCode, passOut)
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
