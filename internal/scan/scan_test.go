// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package scan

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/store"
)

func TestScanPreservesRatingAndRecognisesRename(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "-1_2_3_片.mp4"), []byte("fake video"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(src, "skip.tmp"), []byte("x"), 0o600)
	db, err := store.Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	m := NewManager(db, nil)
	cfgPath := filepath.Join(dir, "config.toml")
	sources := []config.Source{{ID: "main", Name: "主库", Path: src, Enabled: true}}
	if _, err := m.Trigger(sources, dir, "", config.ScanConfig{}, false); err != nil {
		t.Fatal(err)
	}
	waitDone(t, m)
	res, err := db.Browse(context.Background(), store.BrowseParams{SourceID: "main", Dir: "sub", KeepOrganized: true})
	if err != nil || len(res.Items) != 1 {
		t.Fatalf("expected 1 item, got %#v %v", res, err)
	}
	id := res.Items[0].ID
	if _, err := db.SetRating(context.Background(), []int64{id}, 5); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SetWatched(context.Background(), []int64{id}, true, false); err != nil {
		t.Fatal(err)
	}
	// Rename file and rescan.
	if err := os.MkdirAll(filepath.Join(src, "new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(src, "sub", "-1_2_3_片.mp4"), filepath.Join(src, "new", "renamed.mp4")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Trigger(sources, dir, "", config.ScanConfig{}, false); err != nil {
		t.Fatal(err)
	}
	waitDone(t, m)
	got, err := db.GetMedia(context.Background(), id)
	if err != nil || got.RelPath != "new/renamed.mp4" || got.Rating != 5 || !got.Watched {
		t.Fatalf("rename did not keep state: %+v %v", got, err)
	}
	// Remove from disk -> missing, state retained.
	_ = os.Remove(filepath.Join(src, "new", "renamed.mp4"))
	_, _ = m.Trigger(sources, dir, "", config.ScanConfig{}, false)
	waitDone(t, m)
	got, _ = db.GetMedia(context.Background(), id)
	if got.Status != "missing" || got.Rating != 5 {
		t.Fatalf("missing state wrong: %+v", got)
	}
	_ = cfgPath
}

func TestSingleSourceScanPreservesOtherSources(t *testing.T) {
	dir := t.TempDir()
	src1 := filepath.Join(dir, "src1")
	src2 := filepath.Join(dir, "src2")
	src3 := filepath.Join(dir, "src3")
	for _, p := range []string{src1, src2, src3} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src1, "a.mp4"), []byte("video-a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src2, "b.mp4"), []byte("video-b"), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	m := NewManager(db, nil)
	sources := []config.Source{
		{ID: "src1", Name: "源1", Path: src1, Enabled: true},
		{ID: "src2", Name: "源2", Path: src2, Enabled: true},
		{ID: "src3", Name: "源3(停用)", Path: src3, Enabled: false},
	}

	// Full scan first
	if _, err := m.Trigger(sources, dir, "", config.ScanConfig{}, false); err != nil {
		t.Fatal(err)
	}
	waitDone(t, m)

	// Now trigger single-source scan for src2 only (same path as adding a new source in Settings)
	if _, err := m.Trigger(sources, dir, "src2", config.ScanConfig{}, false); err != nil {
		t.Fatal(err)
	}
	waitDone(t, m)

	stats, err := db.SourceStats(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 3 {
		t.Fatalf("expected all 3 sources preserved, got %d: %+v", len(stats), stats)
	}
	res1, err := db.Browse(context.Background(), store.BrowseParams{SourceID: "src1", KeepOrganized: true})
	if err != nil || len(res1.Items) != 1 {
		t.Fatalf("src1 media should be preserved after scanning src2, got %#v %v", res1, err)
	}
}

func waitDone(t *testing.T, m *Manager) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !m.Status().Running {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("scan timed out")
}

func TestUnmountedRootDoesNotMarkLibraryMissingAndSymlinksWork(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	extDir := filepath.Join(dir, "external")
	for _, p := range []string{src, extDir} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, "local.mp4"), []byte("local"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extDir, "linked.mp4"), []byte("linked"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(extDir, filepath.Join(src, "sym_sub"))

	db, err := store.Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	m := NewManager(db, nil)
	sources := []config.Source{{ID: "main", Name: "主库", Path: src, Enabled: true}}

	// 1. followSymlinks=false skips symlinked directory.
	if _, err := m.Trigger(sources, dir, "", config.ScanConfig{}, false); err != nil {
		t.Fatal(err)
	}
	waitDone(t, m)
	resNoSym, _ := db.Browse(context.Background(), store.BrowseParams{SourceID: "main", Q: ".mp4", KeepOrganized: true})
	if resNoSym.Total != 1 {
		t.Fatalf("expected 1 item without followSymlinks, got %+v", resNoSym)
	}

	// 2. followSymlinks=true traverses symlinked directory without infinite loops.
	if _, err := m.Trigger(sources, dir, "", config.ScanConfig{}, true); err != nil {
		t.Fatal(err)
	}
	waitDone(t, m)
	resSym, _ := db.Browse(context.Background(), store.BrowseParams{SourceID: "main", Q: ".mp4", KeepOrganized: true})
	if resSym.Total != 2 {
		t.Fatalf("expected 2 items with followSymlinks, got %+v", resSym)
	}

	// 3. Simulate unmounted source root (missing root directory): existing items must stay 'present', not 'missing'.
	if err := os.RemoveAll(src); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Trigger(sources, dir, "", config.ScanConfig{}, true); err != nil {
		t.Fatal(err)
	}
	waitDone(t, m)
	if m.Status().Error == "" {
		t.Fatalf("expected scan error when source root is missing: %+v", m.Status())
	}
	resAfter, _ := db.Browse(context.Background(), store.BrowseParams{SourceID: "main", Q: ".mp4", KeepOrganized: true})
	for _, it := range resAfter.Items {
		if it.Status != "present" {
			t.Fatalf("unmounted root wrongly marked item missing: %+v", it)
		}
	}
}
