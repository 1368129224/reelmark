// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package store

import (
	"context"
	"math"
	"path/filepath"
	"sync"
	"testing"

	"github.com/1368129224/reelmark/internal/config"
)

func TestStoreDualPoolLifecycleAndFilters(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = s.Close() }()

	ctx := context.Background()
	err = s.SyncSources(ctx, []config.Source{{ID: "main", Name: "主库", Path: dir, Enabled: true}}, dir)
	if err != nil {
		t.Fatalf("sync sources: %v", err)
	}

	// 1. Scan two hardlinked files (same inode & size) in one scan generation: neither overwrites the other.
	n, err := s.ApplyScanBatch(ctx, "main", []ScanItem{
		{RelPath: "catA/a.mp4", Size: 100, MtimeNS: 10, Inode: 999, Ext: ".mp4"},
		{RelPath: "catA/a_hardlink.mp4", Size: 100, MtimeNS: 10, Inode: 999, Ext: ".mp4"},
		{RelPath: "catB/b.mp4", Size: 200, MtimeNS: 20, Inode: 1000, Ext: ".mp4"},
	}, 1)
	if err != nil || n != 3 {
		t.Fatalf("apply scan batch: n=%d err=%v", n, err)
	}

	resAll, err := s.Browse(ctx, BrowseParams{SourceID: "main", Q: ".mp4", KeepOrganized: true})
	if err != nil || resAll.Total != 3 {
		t.Fatalf("expected 3 items including hardlinks, got %+v err=%v", resAll, err)
	}

	idA := resAll.Items[0].ID
	idA2 := resAll.Items[1].ID
	idB := resAll.Items[2].ID

	// 2. Progress NaN safety, watching filter, and >=98% completion reset.
	if _, err := s.UpdateProgressWithDuration(ctx, idA, math.NaN(), 100, true, 0.9, false); err != nil {
		t.Fatalf("nan progress: %v", err)
	}
	if _, err := s.UpdateProgressWithDuration(ctx, idA, 35, 100, true, 0.9, false); err != nil {
		t.Fatalf("35s progress: %v", err)
	}
	resWatching, err := s.Browse(ctx, BrowseParams{SourceID: "main", Dir: "catA", Filter: "watching", KeepOrganized: true})
	if err != nil || resWatching.Total != 1 || resWatching.Items[0].ID != idA {
		t.Fatalf("watching filter mismatch: %+v err=%v", resWatching, err)
	}

	// Ended at 99% marks watched, increments play_count, and resets position to 0.
	mDone, err := s.UpdateProgressWithDuration(ctx, idA, 99, 100, true, 0.9, true)
	if err != nil || !mDone.Watched || mDone.Position != 0 || mDone.PlayCount != 1 {
		t.Fatalf("completion behavior wrong: %+v err=%v", mDone, err)
	}

	// 3. Tag, custom title, random_suffix persistence, search by title/tag, and ListTags.
	if _, err := s.SetOrgMeta(ctx, idA, "精选剧场", "高光片段", 5, true); err != nil {
		t.Fatalf("set org meta: %v", err)
	}
	if _, err := s.SetRating(ctx, []int64{idA}, 5); err != nil {
		t.Fatalf("set rating: %v", err)
	}
	gotA, _ := s.GetMedia(ctx, idA)
	if !gotA.RandomSuffix || !gotA.CustomTitle || gotA.OrgTag != "精选剧场" || gotA.Title != "高光片段" {
		t.Fatalf("persisted meta mismatch: %+v", gotA)
	}
	byTitle, _ := s.Browse(ctx, BrowseParams{SourceID: "main", Q: "高光", KeepOrganized: true})
	if byTitle.Total != 1 || byTitle.Items[0].ID != idA {
		t.Fatalf("title search failed: %+v", byTitle)
	}
	byTag, _ := s.Browse(ctx, BrowseParams{SourceID: "main", Q: "精选剧场", KeepOrganized: true})
	if byTag.Total != 1 || byTag.Items[0].ID != idA {
		t.Fatalf("tag search failed: %+v", byTag)
	}
	tags, err := s.ListTags(ctx, "main", 20)
	if err != nil || len(tags) != 1 || tags[0].Tag != "精选剧场" || tags[0].Count != 1 {
		t.Fatalf("list tags mismatch: %+v err=%v", tags, err)
	}

	// 4. Filter=organized works even when KeepOrganized=false.
	_ = s.MarkOrganized(ctx, idA2, "copy:out.mp4", true)
	resOrg, err := s.Browse(ctx, BrowseParams{SourceID: "main", Dir: "catA", Filter: "organized", KeepOrganized: false})
	if err != nil || resOrg.Total != 1 || resOrg.Items[0].ID != idA2 {
		t.Fatalf("organized filter with KeepOrganized=false failed: %+v err=%v", resOrg, err)
	}

	// 5. Deleted path reappearing starts fresh (does not resurrect old rating/watched/tag).
	_ = s.MarkDeleted(ctx, idA, "", "deleted")
	if _, err := s.ApplyScanBatch(ctx, "main", []ScanItem{
		{RelPath: "catA/a.mp4", Size: 150, MtimeNS: 99, Inode: 2001, Ext: ".mp4"},
	}, 2); err != nil {
		t.Fatalf("rescan deleted path: %v", err)
	}
	reborn, _ := s.GetMedia(ctx, idA)
	if reborn.Status != "present" || reborn.Rating != 0 || reborn.Watched || reborn.OrgTag != "" || reborn.RandomSuffix {
		t.Fatalf("deleted path resurrected stale metadata: %+v", reborn)
	}

	// 6. Concurrent WAL reads while writer runs transactions.
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if _, err := s.SourceStats(ctx); err != nil {
					t.Errorf("concurrent SourceStats err: %v", err)
				}
				if _, err := s.Browse(ctx, BrowseParams{SourceID: "main", KeepOrganized: true}); err != nil {
					t.Errorf("concurrent Browse err: %v", err)
				}
			}
		}()
	}
	for j := 0; j < 20; j++ {
		_, _ = s.SetRating(ctx, []int64{idB}, (j%5)+1)
	}
	wg.Wait()
}
