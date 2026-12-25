// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHostPathForLongestMount(t *testing.T) {
	mounts := []hostMount{
		{Container: "/media", Host: "/mnt/zero/media", Bind: true},
		{Container: "/media/source1", Host: "/mnt/zero/nsfw/download/tgshelf", Bind: true},
		{Container: "/config", Host: "/mnt/ssd/code/reelmark/config", Bind: true},
		{Container: "/", Host: "", Bind: false},
	}
	cases := [][2]string{
		{"/media/source1", "/mnt/zero/nsfw/download/tgshelf"},
		{"/media/source1/精选目录", "/mnt/zero/nsfw/download/tgshelf/精选目录"},
		{"/media/target1", "/mnt/zero/media/target1"},
		{"/config/config.toml", "/mnt/ssd/code/reelmark/config/config.toml"},
		{"/etc/passwd", ""},
	}
	for _, c := range cases {
		if got := hostPathFor(c[0], mounts); got != c[1] {
			t.Errorf("hostPathFor(%q) = %q, want %q", c[0], got, c[1])
		}
	}
	if got := hostPathFor("relative/path", mounts); got != "" {
		t.Errorf("relative path should not map: %q", got)
	}
}

func TestHostMountsFromProcOrFallback(t *testing.T) {
	m := hostMounts()
	if len(m) == 0 {
		t.Skip("no /proc/self/mountinfo available")
	}
	// Verify our container's own real mount appears with a host path.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range m {
		if strings.HasPrefix(wd, x.Container) {
			found = true
			break
		}
	}
	if !found && filepath.IsAbs(wd) {
		t.Logf("mountinfo had %d entries but cwd %s not under any bind mount (expected on bare metal)", len(m), wd)
	}
}
