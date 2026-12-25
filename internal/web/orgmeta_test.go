// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/1368129224/reelmark/internal/store"
)

func TestOrgMetaPersistedAfterReopen(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(src, "clip.mp4"), []byte("0123456789"), 0o600)
	e := newTestServer(t, src)
	e.login(t)
	if r, _ := e.do("POST", "/api/scan", map[string]any{"source": "main"}); r.StatusCode != 202 {
		t.Fatalf("scan status = %d", r.StatusCode)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && e.srv.scanner.Status().Running {
		time.Sleep(20 * time.Millisecond)
	}
	r, m := e.do("GET", "/api/browse?source=main", nil)
	if r.StatusCode != 200 {
		t.Fatalf("browse failed: %d", r.StatusCode)
	}
	b, _ := json.Marshal(m)
	var listing struct {
		Items []struct {
			ID int64 `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(b, &listing)
	if len(listing.Items) != 1 {
		t.Fatalf("expected 1 item: %+v", listing)
	}
	id := listing.Items[0].ID
	for _, step := range []struct {
		path string
		body any
	}{
		{"/api/media/" + itoa(id) + "/watched", map[string]any{"watched": true}},
		{"/api/media/" + itoa(id) + "/org-meta", map[string]any{"tag": "精选", "name": "自定义名字", "stars": 5, "suffix": true}},
	} {
		if r, _ := e.do("POST", step.path, step.body); r.StatusCode != 200 {
			t.Fatalf("%s failed: %d", step.path, r.StatusCode)
		}
	}
	// Reopen the same SQLite file in a fresh Store to verify server-side persistence.
	db, err := store.Open(filepath.Join(e.cfgDir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	got, err := db.GetMedia(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Watched || got.OrgTag != "精选" || got.Title != "自定义名字" || got.OrgStars != 5 {
		t.Fatalf("persisted org meta wrong: %+v", got)
	}
}
