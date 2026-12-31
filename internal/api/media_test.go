// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func scanAndWait(t *testing.T, e *testEnv) {
	t.Helper()
	if r, out := e.do("POST", "/api/scan", map[string]any{"source": "main"}); r.StatusCode != 202 {
		t.Fatalf("scan start failed: %d %#v", r.StatusCode, out)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !e.srv.scanner.Status().Running {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("scan timeout")
}

func browseItems(t *testing.T, e *testEnv, query string) struct {
	Items []struct {
		ID       int64   `json:"id"`
		Name     string  `json:"name"`
		RelPath  string  `json:"rel_path"`
		Title    string  `json:"title"`
		Rating   int     `json:"rating"`
		Watched  bool    `json:"watched"`
		Position float64 `json:"position"`
	} `json:"items"`
	Total int `json:"total"`
} {
	t.Helper()
	r, out := e.do("GET", "/api/browse?"+query, nil)
	if r.StatusCode != 200 {
		t.Fatalf("browse failed: %d %#v", r.StatusCode, out)
	}
	b, _ := json.Marshal(out)
	var res struct {
		Items []struct {
			ID       int64   `json:"id"`
			Name     string  `json:"name"`
			RelPath  string  `json:"rel_path"`
			Title    string  `json:"title"`
			Rating   int     `json:"rating"`
			Watched  bool    `json:"watched"`
			Position float64 `json:"position"`
		} `json:"items"`
		Total int `json:"total"`
	}
	_ = json.Unmarshal(b, &res)
	return res
}

func TestPlaybackRatingProgressAndRange(t *testing.T) {
	src := t.TempDir()
	content := []byte("0123456789abcdefghijklmnopqrstuvwxyz")
	_ = os.WriteFile(filepath.Join(src, "-1_2_3_测试.mp4"), content, 0o600)
	if err := os.Mkdir(filepath.Join(src, "子目录"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(src, "子目录", "inner.mp4"), []byte("inner-content"), 0o600)
	e := newTestServer(t, src)
	e.login(t)
	scanAndWait(t, e)

	rootRes := browseItems(t, e, "source=main")
	if rootRes.Total != 1 || rootRes.Items[0].Title != "测试" {
		t.Fatalf("root browse mismatch: %+v", rootRes)
	}
	subRes := browseItems(t, e, "source=main&path="+urlQueryEscape("子目录"))
	if subRes.Total != 1 || subRes.Items[0].Name != "inner.mp4" {
		t.Fatalf("subdir browse mismatch: %+v", subRes)
	}
	if r, _ := e.do("GET", "/api/browse?source=main&path=../", nil); r.StatusCode != 400 {
		t.Fatalf("traversal dir returned %d", r.StatusCode)
	}
	id := rootRes.Items[0].ID

	// Range streaming.
	req, _ := http.NewRequest("GET", e.base+"/api/media/"+itoa(id)+"/stream", nil)
	req.Header.Set("Range", "bytes=2-7")
	resp, err := e.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "234567" || resp.Header.Get("Accept-Ranges") != "bytes" {
		t.Fatalf("range mismatch: status=%d body=%q headers=%v", resp.StatusCode, body, resp.Header)
	}
	if resp.Header.Get("ETag") == "" || !strings.HasPrefix(resp.Header.Get("Content-Type"), "video/") {
		t.Fatalf("stream headers missing: %v", resp.Header)
	}
	// Download disposition.
	req2, _ := http.NewRequest("GET", e.base+"/api/media/"+itoa(id)+"/stream?download=1", nil)
	resp2, _ := e.client.Do(req2)
	_ = resp2.Body.Close()
	if !strings.HasPrefix(resp2.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("download disposition: %s", resp2.Header.Get("Content-Disposition"))
	}

	// Rating persists in SQLite.
	if r, _ := e.do("POST", "/api/media/"+itoa(id)+"/rating", map[string]any{"stars": 5}); r.StatusCode != 200 {
		t.Fatal("rating failed")
	}
	m, err := e.srv.db.GetMedia(context.Background(), id)
	if err != nil || m.Rating != 5 {
		t.Fatalf("rating not persisted: %+v %v", m, err)
	}

	// Default threshold 90%.
	r1, _ := e.do("POST", "/api/media/"+itoa(id)+"/progress", map[string]any{"position": 500, "duration": 1000})
	if r1.StatusCode != 200 {
		t.Fatal("progress failed")
	}
	m, _ = e.srv.db.GetMedia(context.Background(), id)
	if m.Watched {
		t.Fatal("50% should not be watched at 90% threshold")
	}
	_, out := e.do("POST", "/api/media/"+itoa(id)+"/progress", map[string]any{"position": 910, "duration": 1000, "ended": false})
	if out["watched"] != true {
		t.Fatalf("91%% should be watched: %#v", out)
	}
	// Manual unwatch resets position by default; note 1s throttle: ended/manual bypass via watched endpoint.
	e.do("POST", "/api/media/"+itoa(id)+"/watched", map[string]any{"watched": false})
	m, _ = e.srv.db.GetMedia(context.Background(), id)
	if m.Watched || m.Position != 0 {
		t.Fatalf("manual unwatch failed: %+v", m)
	}

	// Threshold=0 marks on playback start.
	cfg := e.srv.Config()
	cfg.Playback.WatchedThreshold = 0
	if err := e.srv.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	_, out = e.do("POST", "/api/media/"+itoa(id)+"/progress", map[string]any{"position": 0.2, "duration": 1000, "playing": true})
	if out["watched"] != true {
		t.Fatalf("threshold=0 should mark at playback start: %#v", out)
	}
}
