// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The workspace shows where a file will really land: target root + sub-directory template
// (one directory per category) + the extra sub-directory typed by the user.
func TestPreviewNameUsesTargetAndExtraSubdir(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "organized"), 0o700); err != nil {
		t.Fatal(err)
	}
	e := newTestServer(t, src)
	e.login(t)

	r, m := e.do("GET", "/api/settings", nil)
	if r.StatusCode != 200 {
		t.Fatalf("settings status = %d", r.StatusCode)
	}
	cfg, _ := m["config"].(map[string]any)
	targets, _ := cfg["targets"].([]any)
	if len(targets) != 1 {
		t.Fatalf("targets = %#v", cfg["targets"])
	}
	tgt, _ := targets[0].(map[string]any)
	tgt["subdir_template"] = "{{ .Tag }}"
	if resp, out := e.do("PUT", "/api/settings", map[string]any{"targets": targets}); resp.StatusCode != 200 {
		t.Fatalf("put settings = %d %#v", resp.StatusCode, out)
	}

	for _, tc := range []struct {
		subdir  string
		wantRel string
	}{
		{"", "走光/4星-走光-新娘伴娘.mp4"},
		{"精选", "走光/精选/4星-走光-新娘伴娘.mp4"},
	} {
		resp, out := e.do("POST", "/api/settings/preview-name", map[string]any{
			"target_id": "lib", "subdir": tc.subdir, "stars": 4, "tag": "走光", "name": "新娘伴娘", "ext": "mp4",
		})
		if resp.StatusCode != 200 {
			t.Fatalf("preview status = %d (%#v)", resp.StatusCode, out)
		}
		if got, _ := out["path"].(string); got != tc.wantRel {
			t.Fatalf("path = %q, want %q", got, tc.wantRel)
		}
		abs, _ := out["abs"].(string)
		if !strings.HasSuffix(abs, tc.wantRel) || !strings.Contains(abs, "organized") {
			t.Fatalf("abs = %q, want it under the target root", abs)
		}
	}
}
