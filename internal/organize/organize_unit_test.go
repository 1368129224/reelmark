// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package organize

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/store"
)

func TestSameBatchOverwriteCollisionAndUndoRelPathSync(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	tgt := filepath.Join(dir, "tgt")
	for _, p := range []string{src, tgt} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, "clip1.mp4"), []byte("AAA"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "clip2.mp4"), []byte("BBBB"), 0o600); err != nil {
		t.Fatal(err)
	}

	db, err := store.Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	cfg := config.Default()
	cfg.Sources = []config.Source{{ID: "main", Name: "主库", Path: src, Enabled: true}}
	cfg.Targets = []config.Target{{
		ID: "lib", Name: "整理", Path: tgt, Mode: "move", OnConflict: "overwrite",
		Template: "固定同名", SubdirTemplate: "子文件夹",
	}}
	cfg.Normalize()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = db.SyncSources(ctx, cfg.Sources, dir)
	_, _ = db.ApplyScanBatch(ctx, "main", []store.ScanItem{
		{RelPath: "clip1.mp4", Size: 3, MtimeNS: 1, Inode: 101, Ext: ".mp4"},
		{RelPath: "clip2.mp4", Size: 4, MtimeNS: 2, Inode: 102, Ext: ".mp4"},
	}, 1)
	res, _ := db.Browse(ctx, store.BrowseParams{SourceID: "main", KeepOrganized: true})
	id1, id2 := res.Items[0].ID, res.Items[1].ID

	eng := New(db, filepath.Join(dir, "config.toml"), func() *config.Config { return cfg }, nil)
	eng.Start(ctx)

	// 1. Even with OnConflict="overwrite", two items in the same batch must NOT overwrite and destroy each other!
	bid, err := eng.Enqueue(Params{TargetID: "lib", IDs: []int64{id1, id2}, Confirm: true})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		b, _, _ := db.GetBatch(ctx, bid)
		if b.Status != "running" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(tgt, "子文件夹", "固定同名.mp4")); err != nil {
		t.Fatalf("first item missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tgt, "子文件夹", "固定同名 (1).mp4")); err != nil {
		t.Fatalf("second item collided and was lost instead of renamed: %v", err)
	}

	// 2. Place a new colliding file at clip1.mp4 before Undo -> Undo must rename to clip1 (1).mp4 AND update DB rel_path!
	if err := os.WriteFile(filepath.Join(src, "clip1.mp4"), []byte("NEW_OCCUPANT"), 0o600); err != nil {
		t.Fatal(err)
	}
	restored, failed, err := eng.Undo(ctx, bid)
	if err != nil || restored != 2 || len(failed) != 0 {
		t.Fatalf("undo failed: restored=%d failed=%+v err=%v", restored, failed, err)
	}
	m1, _ := db.GetMedia(ctx, id1)
	if m1.RelPath != "clip1 (1).mp4" || m1.Status != "present" || m1.Organized {
		t.Fatalf("expected m1 rel_path updated to 'clip1 (1).mp4', got %+v", m1)
	}
	// Empty created target subdirectory should also be pruned cleanly.
	if _, err := os.Stat(filepath.Join(tgt, "子文件夹")); !os.IsNotExist(err) {
		t.Fatalf("expected empty target subdir pruned after undo, err=%v", err)
	}
}
