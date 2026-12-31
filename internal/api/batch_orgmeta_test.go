// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBatchOrgTagAndTitle(t *testing.T) {
	src := t.TempDir()
	for _, name := range []string{"raw1.mp4", "raw2.mp4"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte("data-"+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e := newTestServer(t, src)
	e.login(t)
	scanAndWait(t, e)
	items := browseItems(t, e, "source=main&path=")
	if len(items.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items.Items))
	}
	id0, id1 := items.Items[0].ID, items.Items[1].ID

	r, _ := e.do("POST", "/api/media/"+itoa(id0)+"/org-meta", map[string]any{"tag": "原分类", "name": "原名"})
	if r.StatusCode != 200 {
		t.Fatalf("seed org-meta failed: %d", r.StatusCode)
	}
	r.Body.Close()

	r, _ = e.do("POST", "/api/media/batch", map[string]any{"ids": []int64{id0, id1}, "action": "tag", "tag": "批量分类"})
	if r.StatusCode != 200 {
		t.Fatalf("batch tag failed: %d", r.StatusCode)
	}
	r.Body.Close()

	r, _ = e.do("POST", "/api/media/batch", map[string]any{"ids": []int64{id0, id1}, "action": "name", "names": []string{"合集1", "合集2"}})
	if r.StatusCode != 200 {
		t.Fatalf("batch name failed: %d", r.StatusCode)
	}
	r.Body.Close()

	r, _ = e.do("POST", "/api/media/batch", map[string]any{"ids": []int64{id0, id1}, "action": "name", "names": []string{"只有一个"}})
	if r.StatusCode != 400 {
		t.Fatalf("expected 400 for mismatched names, got %d", r.StatusCode)
	}
	r.Body.Close()

	_, out := e.do("GET", "/api/browse?source=main&path=", nil)
	b, _ := json.Marshal(out)
	var after struct {
		Items []struct {
			ID     int64  `json:"id"`
			OrgTag string `json:"org_tag"`
			Title  string `json:"title"`
		} `json:"items"`
	}
	if err := json.Unmarshal(b, &after); err != nil {
		t.Fatalf("decode after: %v", err)
	}
	byID := map[int64][2]string{}
	for _, it := range after.Items {
		byID[it.ID] = [2]string{it.OrgTag, it.Title}
	}
	if got := byID[id0]; got != [2]string{"批量分类", "合集1"} {
		t.Fatalf("id0 got %v", got)
	}
	if got := byID[id1]; got != [2]string{"批量分类", "合集2"} {
		t.Fatalf("id1 got %v", got)
	}
}
