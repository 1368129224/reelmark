// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"net/http"
	"testing"
)

func TestMobileRoutingAndSafeLoginNext(t *testing.T) {
	e := newTestServer(t, t.TempDir())
	noRedirect := &http.Client{Jar: e.client.Jar, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	const mobileUA = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148"

	get := func(path, ua string, client *http.Client) *http.Response {
		t.Helper()
		req, _ := http.NewRequest("GET", e.base+path, nil)
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// Unauthenticated /m redirects to login preserving next=/m.
	r := get("/m", mobileUA, noRedirect)
	_ = r.Body.Close()
	if r.StatusCode != http.StatusFound || r.Header.Get("Location") != "/login?next=%2Fm" {
		t.Fatalf("unauth /m redirect: status=%d loc=%s", r.StatusCode, r.Header.Get("Location"))
	}

	e.login(t)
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
