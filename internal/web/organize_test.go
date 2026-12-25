// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func waitBatchDone(t *testing.T, e *testEnv, id int64) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	var lastB any
	for time.Now().Before(deadline) {
		b, _, err := e.srv.db.GetBatch(context.Background(), id)
		lastB = b
		if err == nil && b.Status != "running" {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	_, _, lastErr := e.srv.db.GetBatch(context.Background(), id)
	t.Fatalf("batch %d did not finish, last=%+v err=%v", id, lastB, lastErr)
}

func TestOrganizePreviewMoveUndoCopyAndDelete(t *testing.T) {
	src := t.TempDir()
	sub := filepath.Join(src, "走光")
	_ = os.MkdirAll(sub, 0o755)
	files := []string{"-1_2_3_甲.mp4", "-1_2_4_乙.mp4", "-1_2_5_丙.mp4"}
	for _, n := range files {
		if err := os.WriteFile(filepath.Join(sub, n), []byte("data-"+n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e := newTestServer(t, src)
	e.login(t)
	scanAndWait(t, e)
	res := browseItems(t, e, "source=main&path="+urlQueryEscape("走光"))
	if len(res.Items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(res.Items))
	}
	a, b, c := res.Items[0].ID, res.Items[1].ID, res.Items[2].ID
	e.do("POST", "/api/media/"+itoa(a)+"/watched", map[string]any{"watched": true})
	e.do("POST", "/api/media/"+itoa(a)+"/rating", map[string]any{"stars": 5})
	e.do("POST", "/api/media/"+itoa(b)+"/watched", map[string]any{"watched": true}) // watched but unrated
	e.do("POST", "/api/media/"+itoa(c)+"/rating", map[string]any{"stars": 3})       // rated but unwatched

	// Default one-click condition: watched AND rating >= 1.
	r, plan := e.do("GET", "/api/organize/preview?source=main", nil)
	if r.StatusCode != 200 || plan["count"].(float64) != 1 {
		t.Fatalf("preview count expected 1: %#v", plan)
	}

	// Confirmation required by default.
	r, need := e.do("POST", "/api/organize/run", map[string]any{"target_id": "lib"})
	if r.StatusCode != 409 || need["need_confirm"] != true {
		t.Fatalf("expected confirmation 409: %d %#v", r.StatusCode, need)
	}
	// Explicit custom name for A.
	r, run := e.do("POST", "/api/organize/run", map[string]any{"target_id": "lib", "ids": []int64{a}, "stars": 4, "tag": "精选", "name": "改名", "confirm": true})
	if r.StatusCode != 202 {
		t.Fatalf("run failed: %d %#v", r.StatusCode, run)
	}
	bid := int64(run["batch_id"].(float64))
	waitBatchDone(t, e, bid)
	tgtRoot := filepath.Join(e.cfgDir, "organized")
	// Relative target path was resolved against config directory.
	if _, err := os.Stat(filepath.Join(tgtRoot, "4星-精选-改名.mp4")); err != nil {
		entries, _ := os.ReadDir(e.cfgDir)
		t.Fatalf("moved target missing: %v (dir entries %v)", err, entries)
	}
	ma, _ := e.srv.db.GetMedia(context.Background(), a)
	if ma.Status != "organized" || !ma.Organized || ma.Rating != 5 {
		t.Fatalf("media state after organize wrong: %+v", ma)
	}
	if _, err := os.Stat(filepath.Join(sub, files[0])); !os.IsNotExist(err) {
		t.Fatal("source should have moved")
	}

	// Undo restores original path and metadata.
	ru, undo := e.do("POST", "/api/organize/batches/"+itoa(bid)+"/undo", map[string]any{})
	if ru.StatusCode != 200 || undo["restored"].(float64) != 1 {
		t.Fatalf("undo failed: %d %#v", ru.StatusCode, undo)
	}
	if _, err := os.Stat(filepath.Join(sub, files[0])); err != nil {
		t.Fatalf("source not restored: %v", err)
	}
	ma, _ = e.srv.db.GetMedia(context.Background(), a)
	if ma.Status != "present" || ma.Organized {
		t.Fatalf("status not restored: %+v", ma)
	}

	// Path traversal in explicit subdirectory is rejected.
	rc, runC := e.do("POST", "/api/organize/run", map[string]any{"target_id": "lib", "ids": []int64{a}, "mode": "copy", "subdir": "../escape-test", "confirm": true})
	if rc.StatusCode != 400 {
		t.Fatalf("traversal subdir should return 400, got %d (%#v)", rc.StatusCode, runC)
	}
	// Direct safe copy without traversal
	rc, runC2 := e.do("POST", "/api/organize/run", map[string]any{"target_id": "lib", "ids": []int64{a}, "mode": "copy", "subdir": "副本", "confirm": true})
	if rc.StatusCode != 202 {
		t.Fatalf("copy enqueue failed: %d %#v", rc.StatusCode, runC2)
	}
	bc2 := int64(runC2["batch_id"].(float64))
	waitBatchDone(t, e, bc2)
	if _, err := os.Stat(filepath.Join(sub, files[0])); err != nil {
		t.Fatal("copy mode removed source")
	}
	if _, err := os.Stat(filepath.Join(tgtRoot, "副本")); err != nil {
		t.Fatalf("copy subdir missing: %v", err)
	}
	// Traversal subdir must not create anything outside target root.
	if _, err := os.Stat(filepath.Join(e.cfgDir, "escape-test")); err == nil {
		t.Fatal("path traversal created directory outside target")
	}

	// Delete requires confirmation by default and physically removes file.
	rd, nd := e.do("DELETE", "/api/media/"+itoa(c), nil)
	if rd.StatusCode != 409 || nd["need_confirm"] != true {
		t.Fatalf("delete should need confirmation: %d %#v", rd.StatusCode, nd)
	}
	if _, err := os.Stat(filepath.Join(sub, files[2])); err != nil {
		t.Fatal("file was deleted before confirmation")
	}
	rd2, out := e.do("DELETE", "/api/media/"+itoa(c)+"?confirm=1", nil)
	if rd2.StatusCode != 200 || out["deleted"].(float64) != 1 {
		t.Fatalf("confirmed delete failed: %d %#v", rd2.StatusCode, out)
	}
	if _, err := os.Stat(filepath.Join(sub, files[2])); !os.IsNotExist(err) {
		t.Fatal("file still exists after confirmed delete")
	}
	// DataDir audit log persisted (config dir's parent in test helper is per-test temp dir).
	if _, err := os.Stat(filepath.Join(filepath.Dir(e.cfgDir), "reelmark.log")); err == nil {
		// audit log is stored in dataDir; find via s.opts in same package
	}
	if st, err := os.Stat(filepath.Join(e.srv.opts.DataDir, "reelmark.log")); err != nil || st.Size() == 0 {
		t.Fatalf("audit log missing: %v", err)
	}
	_ = b
}
