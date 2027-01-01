// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package transcode

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/store"
)

func TestThumbManagerAndVariantLRU(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	db, err := store.Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	cfg := config.Default()
	cfg.Transcode.CacheMaxMB = 1 // 1 MB budget
	mgr := New(db, cacheDir, func() *config.Config { return cfg }, func(id int64) (string, float64, error) {
		return "", 0, os.ErrNotExist
	}, nil)

	// 1. True per-variant LRU eviction (oldest out.mp4 evicted first, newly protected kept).
	p1 := filepath.Join(cacheDir, "10", "720p", "out.mp4")
	p2 := filepath.Join(cacheDir, "10", "540p", "out.mp4")
	p3 := filepath.Join(cacheDir, "11", "720p", "out.mp4")
	for _, p := range []string{p1, p2, p3} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, 512*1024), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t0 := time.Now().Add(-10 * time.Minute)
	t1 := time.Now().Add(-5 * time.Minute)
	t2 := time.Now().Add(-1 * time.Minute)
	_ = os.Chtimes(p1, t0, t0) // oldest -> should be evicted
	_ = os.Chtimes(p3, t1, t1)
	_ = os.Chtimes(p2, t2, t2) // newer sibling in media 10 -> must survive!

	mgr.Cleanup(p2)
	if _, err := os.Stat(p1); !os.IsNotExist(err) {
		t.Fatalf("expected oldest variant p1 evicted, err=%v", err)
	}
	if _, err := os.Stat(p2); err != nil {
		t.Fatalf("expected sibling variant p2 retained, err=%v", err)
	}
	if _, err := os.Stat(p3); err != nil {
		t.Fatalf("expected variant p3 retained under 1MB cap, err=%v", err)
	}

	// 2. Thumbnail generation on real tiny video if ffmpeg is installed.
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		vid := filepath.Join(dir, "clip.webm")
		cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
			"-f", "lavfi", "-i", "color=c=blue:s=320x180:d=2", "-c:v", "libvpx-vp9", "-b:v", "150k", vid)
		if err := cmd.Run(); err == nil {
			thumbPath, err := mgr.Thumbs().Ensure(context.Background(), 42, 12345, vid, 2.0)
			if err != nil {
				t.Fatalf("thumb ensure failed: %v", err)
			}
			st, err := os.Stat(thumbPath)
			if err != nil || st.Size() < 100 {
				t.Fatalf("invalid thumb output: %v %+v", err, st)
			}
		}
	}
}
