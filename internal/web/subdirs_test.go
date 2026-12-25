// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestTargetSubdirsListingCreateAndSafety(t *testing.T) {
	e := newTestServer(t, t.TempDir())
	e.login(t)
	tgtRoot := filepath.Join(e.cfgDir, "organized")
	outside := t.TempDir()
	for _, d := range []string{"z-dir", "a-dir/sub"} {
		if err := os.MkdirAll(filepath.Join(tgtRoot, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(tgtRoot, "a-file.mp4"), []byte("x"), 0o600)
	_ = os.Symlink(outside, filepath.Join(tgtRoot, "symlink-dir"))

	type dirItem struct {
		Name    string `json:"name"`
		Path    string `json:"path"`
		AbsPath string `json:"abs_path"`
	}
	type listing struct {
		Path   string    `json:"path"`
		Parent string    `json:"parent"`
		Abs    string    `json:"abs_path"`
		Dirs   []dirItem `json:"dirs"`
	}
	get := func(q string) (int, listing) {
		r, m := e.do("GET", "/api/targets/lib/subdirs"+q, nil)
		b, _ := json.Marshal(m)
		var l listing
		_ = json.Unmarshal(b, &l)
		return r.StatusCode, l
	}

	code, l := get("")
	if code != 200 || len(l.Dirs) != 2 || l.Dirs[0].Name != "a-dir" || l.Dirs[1].Name != "z-dir" {
		t.Fatalf("root listing wrong: code=%d %+v", code, l)
	}
	_, sub := get("?path=a-dir")
	if sub.Parent != "" || len(sub.Dirs) != 1 || sub.Dirs[0].Path != "a-dir/sub" {
		t.Fatalf("nested listing wrong: %+v", sub)
	}
	if code, _ := get("?path=../"); code != 400 {
		t.Fatalf("traversal should return 400, got %d", code)
	}

	r, created := e.do("POST", "/api/targets/lib/mkdir", map[string]any{"subdir": "a-dir/新文件夹"})
	if r.StatusCode != 200 {
		t.Fatalf("mkdir failed: %d %#v", r.StatusCode, created)
	}
	absNew, ok := created["abs_path"].(string)
	if !ok || absNew == "" {
		t.Fatalf("mkdir missing abs_path: %#v", created)
	}
	if st, err := os.Stat(absNew); err != nil || !st.IsDir() {
		t.Fatalf("new folder not created on disk: %v", err)
	}
	_, l2 := get("?path=a-dir")
	if len(l2.Dirs) != 2 {
		t.Fatalf("new folder not listed: %+v", l2)
	}
}
