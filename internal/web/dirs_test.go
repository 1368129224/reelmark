// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBrowseDirsAndMkdir(t *testing.T) {
	e := newTestServer(t, t.TempDir())
	e.login(t)
	root := filepath.Join(e.cfgDir, "media")
	outside := t.TempDir()
	for _, d := range []string{"z-dir", "a-dir/sub", "@eaDir"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(root, "clip.mp4"), []byte("x"), 0o600)
	_ = os.Symlink(outside, filepath.Join(root, "link"))

	type dirItem struct {
		Name    string `json:"name"`
		Path    string `json:"path"`
		AbsPath string `json:"abs_path"`
	}
	type browseResp struct {
		AbsPath string    `json:"abs_path"`
		Parent  string    `json:"parent"`
		Dirs    []dirItem `json:"dirs"`
	}
	browse := func(sub string) (int, browseResp) {
		r, m := e.do("POST", "/api/dirs/browse", map[string]any{"root": root, "sub": sub})
		b, _ := json.Marshal(m)
		var out browseResp
		_ = json.Unmarshal(b, &out)
		return r.StatusCode, out
	}
	code, l := browse("")
	if code != 200 || len(l.Dirs) != 3 || l.Dirs[0].Name != "@eaDir" || l.Dirs[1].Name != "a-dir" {
		t.Fatalf("root list wrong: %d %+v", code, l)
	}
	_, sub := browse("a-dir")
	if sub.AbsPath != filepath.Join(root, "a-dir") || sub.Parent != "" || len(sub.Dirs) != 1 || sub.Dirs[0].Path != "a-dir/sub" {
		t.Fatalf("nested list wrong: %+v", sub)
	}
	if code, _ := browse("../"); code != 400 {
		t.Fatalf("traversal should fail: %d", code)
	}
	r, created := e.do("POST", "/api/dirs/mkdir", map[string]any{"root": root, "sub": "a-dir/新建目录"})
	if r.StatusCode != 200 {
		t.Fatalf("mkdir failed: %d %#v", r.StatusCode, created)
	}
	abs, _ := created["abs_path"].(string)
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		t.Fatalf("created dir not on disk: %v", err)
	}
	_, after := browse("a-dir")
	if len(after.Dirs) != 2 {
		t.Fatalf("new dir not listed: %+v", after)
	}
	if r, _ := e.do("POST", "/api/dirs/mkdir", map[string]any{"root": root, "sub": "../escape"}); r.StatusCode != 400 {
		t.Fatalf("escape name should fail: %d", code)
	}
}
