// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"bufio"
	"fmt"
	"os"
	"path"
	"strings"
)

// hostMount maps a container mount point to its host-side source path.
type hostMount struct {
	Container string // container mount point (cleaned absolute path)
	Host      string // host-side path observed via mountinfo, or "" when unknown
	Bind      bool   // true when this is a bind mount of a host path
}

// hostMounts reads /proc/self/mountinfo and extracts bind mounts so the UI can
// display the corresponding host path for container paths. Best-effort: if
// mountinfo is unavailable, callers simply fall back to showing the container path.
func hostMounts() []hostMount {
	f, err := os.Open("/proc/self/mountinfo") // #nosec G304 -- fixed procfs path
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []hostMount
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), " ")
		// Format: id parent major:minor root mount_point options - fs_type source super_options
		sep := -1
		for i, f := range fields {
			if f == "-" {
				sep = i
				break
			}
		}
		if sep < 0 || sep+2 >= len(fields) {
			continue
		}
		mountPoint, err := unescapeMountPath(fields[4])
		if err != nil || !path.IsAbs(mountPoint) {
			continue
		}
		root, err := unescapeMountPath(fields[3])
		if err != nil {
			continue
		}
		fsType := fields[sep+1]
		source := fields[sep+2]
		// Bind mounts / host directories: fstype is not a pseudo fs and the
		// mountinfo "root" is a real host path (not "/" on overlay layers).
		if isVirtualFSType(fsType) {
			continue
		}
		host := ""
		bind := false
		if root != "/" && path.IsAbs(root) {
			host = root
			bind = true
		} else if path.IsAbs(source) && !strings.HasPrefix(source, "/dev/") && fsType != "overlay" {
			host = source
			bind = true
		}
		if host != "" {
			out = append(out, hostMount{Container: path.Clean(mountPoint), Host: path.Clean(host), Bind: bind})
		}
	}
	return out
}

func unescapeMountPath(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+3 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		var v rune
		if _, err := fmt.Sscanf(s[i+1:i+4], "\\%03o", &v); err != nil {
			b.WriteByte(s[i])
			continue
		}
		b.WriteRune(v)
		i += 3
	}
	return b.String(), nil
}

func isVirtualFSType(t string) bool {
	switch t {
	case "proc", "sysfs", "devtmpfs", "tmpfs", "cgroup", "cgroup2", "devpts", "mqueue", "hugetlbfs", "securityfs", "pstore", "debugfs", "tracefs", "autofs", "nsfs", "squashfs", "fusectl", "configfs", "rpc_pipefs", "binfmt_misc", "overlay":
		return true
	}
	return false
}

// hostPathFor resolves a container path to its host-side equivalent using the
// longest matching mount point. Returns "" when no bind mount covers it.
func hostPathFor(p string, mounts []hostMount) string {
	p = path.Clean(p)
	if !path.IsAbs(p) {
		return ""
	}
	best := -1
	for i, m := range mounts {
		if !m.Bind || m.Host == "" {
			continue
		}
		if p == m.Container || strings.HasPrefix(p, strings.TrimSuffix(m.Container, "/")+"/") {
			if best < 0 || len(m.Container) > len(mounts[best].Container) {
				best = i
			}
		}
	}
	if best < 0 {
		return ""
	}
	m := mounts[best]
	rel := strings.TrimPrefix(p, m.Container)
	return path.Join(m.Host, rel)
}
