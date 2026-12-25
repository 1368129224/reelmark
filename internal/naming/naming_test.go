// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package naming

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSafeJoinRejectsTraversalAndSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "ok"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"../x", "/etc/passwd", `..\x`, "link/x.mp4", "C:x"} {
		if _, err := SafeJoin(root, rel); err == nil {
			t.Fatalf("SafeJoin(%q) should fail", rel)
		}
	}
	p, err := SafeJoin(root, "ok/a.mp4")
	if err != nil || p != filepath.Join(root, "ok", "a.mp4") {
		t.Fatalf("legitimate join failed: %s %v", p, err)
	}
}

func TestSanitizeAndDefaultName(t *testing.T) {
	if got := Sanitize(`../CON:a/b`); got == "" || filepath.Base(got) != got {
		t.Fatalf("unsafe name: %q", got)
	}
	if got := DefaultName("-100123_45_999_(1).mp4"); got != "未命名" {
		t.Fatalf("got %q", got)
	}
	if got := DefaultName("-100123_45_999_美女.mp4"); got != "美女" {
		t.Fatalf("got %q", got)
	}
}
