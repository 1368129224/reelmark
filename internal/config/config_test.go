// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSavePreservesCommentsAndArrayTables(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.toml")
	text := defaultConfigText + `
# 我的源注释
[[sources]]
id = "main"
name = "库一"
path = "/tmp/src" # 行尾注释
enabled = true
exclude = [".*"]

[[targets]]
id = "lib"
name = "整理"
path = "/tmp/dst"
mode = "move"
on_conflict = "rename"
template = "{{ .Stars }}-{{ .Tag }}-{{ .Name }}"
subdir_template = ""
`
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	c.Playback.WatchedThreshold = 0.8
	c.Sources[0].Path = "/tmp/src2"
	if err := Save(p, c); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	s := string(b)
	if !strings.Contains(s, "# 我的源注释") || !strings.Contains(s, "# reelmark configuration") {
		t.Fatalf("comments lost:\n%s", s)
	}
	if !strings.Contains(s, `watched_threshold = 0.8`) {
		t.Fatalf("threshold not updated:\n%s", s)
	}
	c2, err := Load(p)
	if err != nil || len(c2.Sources) != 1 || c2.Sources[0].Path != "/tmp/src2" || c2.Playback.WatchedThreshold != 0.8 {
		t.Fatalf("reload mismatch: %#v %v", c2, err)
	}
}

func TestValidateRejectsBadConfig(t *testing.T) {
	c := Default()
	c.Playback.WatchedThreshold = 1.5
	c.Targets = []Target{{ID: "bad id", Path: "/x", Mode: "bad"}}
	if len(c.Validate()) == 0 {
		t.Fatal("expected validation errors")
	}
}

func TestSaveClearsEmptiedArrayTablesAndPadIntWorks(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.toml")
	c := Default()
	c.Sources = []Source{{ID: "s1", Name: "S1", Path: "/tmp/s1", Enabled: true}}
	c.Targets = []Target{{ID: "t1", Name: "T1", Path: "/tmp/t1", Mode: "move", OnConflict: "rename", Template: "{{ pad 2 .Index }}-{{ .Name }}"}}
	if errs := c.Validate(); len(errs) > 0 {
		t.Fatalf("pad 2 .Index should validate cleanly: %v", errs)
	}
	if err := Save(p, c); err != nil {
		t.Fatal(err)
	}
	c.Sources = nil
	c.Targets = nil
	if err := Save(p, c); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Sources) != 0 || len(reloaded.Targets) != 0 {
		t.Fatalf("emptied array tables should be removed from config.toml, got sources=%d targets=%d", len(reloaded.Sources), len(reloaded.Targets))
	}
}
