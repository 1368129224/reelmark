// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMoveHidesRowAndUsesSavedMeta(t *testing.T) {
	src := t.TempDir()
	for _, name := range []string{"raw1.mp4", "raw2.mp4"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte("data-"+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e := newTestServer(t, src)
	// Default config has keep_organized_in_list=true.
	e.login(t)
	scanAndWait(t, e)
	items := browseItems(t, e, "source=main&path=")
	if len(items.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items.Items))
	}
	var moveID, copyID int64
	for _, it := range items.Items {
		if it.Name == "raw1.mp4" {
			moveID = it.ID
		} else if it.Name == "raw2.mp4" {
			copyID = it.ID
		}
	}

	// Save rating, watched and custom tag/name on moveID.
	e.do("POST", "/api/media/"+itoa(moveID)+"/rating", map[string]any{"stars": 4})
	e.do("POST", "/api/media/"+itoa(moveID)+"/watched", map[string]any{"watched": true})
	if r, _ := e.do("POST", "/api/media/"+itoa(moveID)+"/org-meta", map[string]any{"tag": "走光", "name": "商场特写"}); r.StatusCode != 200 {
		t.Fatalf("org-meta failed: %d", r.StatusCode)
	}

	// Batch-style run (no explicit tag/name override in run body) must use saved meta.
	r, run := e.do("POST", "/api/organize/run", map[string]any{
		"target_id": "lib", "ids": []int64{moveID}, "mode": "move",
		"template": "{{ .Stars }}星-{{ .Tag }}-{{ .Name }}", "confirm": true,
	})
	if r.StatusCode != 202 {
		t.Fatalf("run failed: %d %#v", r.StatusCode, run)
	}
	waitBatchDone(t, e, int64(run["batch_id"].(float64)))
	if _, err := os.Stat(filepath.Join(e.cfgDir, "organized", "4星-走光-商场特写.mp4")); err != nil {
		t.Fatalf("expected organized file using saved tag/name, got err: %v", err)
	}
	// Moved row must not appear in default browse list even with keep_organized_in_list=true.
	after := browseItems(t, e, "source=main&path=")
	if len(after.Items) != 1 || after.Items[0].ID != copyID {
		t.Fatalf("moved file should be removed from list, got %+v", after.Items)
	}

	// Copy-organized row remains in list when keep_organized_in_list=true.
	e.do("POST", "/api/media/"+itoa(copyID)+"/org-meta", map[string]any{"tag": "复制类", "name": "复制名"})
	r, runC := e.do("POST", "/api/organize/run", map[string]any{
		"target_id": "lib", "ids": []int64{copyID}, "mode": "copy",
		"template": "{{ .Tag }}-{{ .Name }}", "subdir_template": "子类-{{ .Tag }}", "confirm": true,
	})
	if r.StatusCode != 202 {
		t.Fatalf("copy run failed: %d %#v", r.StatusCode, runC)
	}
	waitBatchDone(t, e, int64(runC["batch_id"].(float64)))
	if _, err := os.Stat(filepath.Join(e.cfgDir, "organized", "子类-复制类", "复制类-复制名.mp4")); err != nil {
		t.Fatalf("subdir template should also use saved tag/name: %v", err)
	}
	afterCopy := browseItems(t, e, "source=main&path=")
	if len(afterCopy.Items) != 1 || afterCopy.Items[0].Name != "raw2.mp4" {
		t.Fatalf("copied source should remain in list with organized tag, got %+v", afterCopy.Items)
	}
}
