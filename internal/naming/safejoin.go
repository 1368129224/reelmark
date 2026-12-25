// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package naming

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var ErrOutsideRoot = errors.New("path escapes configured root")

// SafeJoin joins a relative path under root and rejects traversal, absolute
// paths, Windows separators, NUL bytes and symlink escapes.
func SafeJoin(root, rel string) (string, error) {
	if strings.IndexByte(rel, 0) >= 0 || strings.IndexByte(root, 0) >= 0 {
		return "", fmt.Errorf("%w: NUL byte", ErrOutsideRoot)
	}
	if strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "\\") || hasDrivePrefix(rel) {
		return "", fmt.Errorf("%w: absolute path %q", ErrOutsideRoot, rel)
	}
	if strings.Contains(rel, "\\") {
		return "", fmt.Errorf("%w: backslash is not allowed", ErrOutsideRoot)
	}
	rootReal, err := evalRoot(root)
	if err != nil {
		return "", err
	}
	final, err := filepath.Abs(filepath.Join(rootReal, rel))
	if err != nil {
		return "", err
	}
	final = filepath.Clean(final)
	if !within(rootReal, final) {
		return "", fmt.Errorf("%w: %q", ErrOutsideRoot, rel)
	}
	return final, checkSymlinks(rootReal, final)
}

func evalRoot(root string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", errors.New("root is empty")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(real), nil
	}
	return filepath.Clean(abs), nil
}

func checkSymlinks(rootReal, final string) error {
	existing := final
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing || existing == rootReal || len(parent) < len(rootReal) {
			break
		}
		existing = parent
	}
	if existing == rootReal {
		return nil
	}
	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		if os.IsNotExist(err) {
			if st, lerr := os.Lstat(existing); lerr == nil && st.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("%w: dangling symlink", ErrOutsideRoot)
			}
			return nil
		}
		return err
	}
	if !within(rootReal, filepath.Clean(resolved)) {
		return fmt.Errorf("%w: symlink escapes root", ErrOutsideRoot)
	}
	return nil
}

func within(root, p string) bool {
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}

func hasDrivePrefix(p string) bool {
	return len(p) >= 2 && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) && p[1] == ':'
}
