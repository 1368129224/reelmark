// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/naming"
)

// browseDirsInput accepts an absolute container path (from the settings form)
// and an optional sub-path to list. It resolves to a real directory under the
// configured root, rejecting traversal and symlinks.
type browseDirsInput struct {
	Root string `json:"root"`
	Sub  string `json:"sub"`
	Name string `json:"name"`
}

func (s *Server) resolveBrowseDirs(in browseDirsInput) (root, abs, rel string, err error) {
	root = config.ResolvePath(s.opts.ConfigPath, strings.TrimSpace(in.Root))
	rel, err = cleanBrowseDir(in.Sub)
	if err != nil {
		return "", "", "", err
	}
	abs, err = naming.SafeJoin(root, rel)
	if err != nil {
		return "", "", "", err
	}
	return root, abs, rel, nil
}

func (s *Server) listBrowseDirs(root, abs, rel string, mounts []hostMount) ([]map[string]string, error) {
	entries, err := os.ReadDir(abs) // #nosec G304 -- SafeJoin confined to configured root
	if err != nil {
		return nil, err
	}
	dirs := []map[string]string{}
	for _, e := range entries {
		if len(dirs) >= 1000 {
			break
		}
		// Only real directories; symlinks could escape the configured root.
		if e.Type()&os.ModeSymlink != 0 || !e.IsDir() {
			continue
		}
		relDir := e.Name()
		absDir := filepath.Join(abs, e.Name())
		if rel != "" {
			relDir = rel + "/" + e.Name()
		}
		hp := hostPathFor(absDir, mounts)
		dirs = append(dirs, map[string]string{
			"name": e.Name(), "path": filepath.ToSlash(relDir), "abs_path": absDir, "host_path": hp,
		})
	}
	sort.Slice(dirs, func(i, j int) bool { return strings.ToLower(dirs[i]["name"]) < strings.ToLower(dirs[j]["name"]) })
	return dirs, nil
}

func browseParent(rel string) string {
	parent := path.Dir(rel)
	if rel == "" || parent == "." {
		return ""
	}
	return parent
}

// POST /api/dirs/browse: list subdirectories of any settings path (source or target).
func (s *Server) handleBrowseDirs(w http.ResponseWriter, r *http.Request) {
	var in browseDirsInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}
	root, abs, rel, err := s.resolveBrowseDirs(in)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	dirs, err := s.listBrowseDirs(root, abs, rel, hostMounts())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "读取目录失败: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"root": root, "path": rel, "abs_path": abs, "parent": browseParent(rel), "dirs": dirs,
		"host_path": hostPathFor(abs, hostMounts()),
	})
}

// POST /api/dirs/mkdir: create a subdirectory under any settings path.
func (s *Server) handleBrowseMkdir(w http.ResponseWriter, r *http.Request) {
	var in browseDirsInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}
	sub := strings.TrimSpace(in.Sub)
	if name := strings.TrimSpace(in.Name); name != "" {
		if strings.ContainsAny(name, `/\\`) || strings.Contains(name, "..") {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "文件夹名称不合法"})
			return
		}
		sub = name
		if cleanParent, err := cleanBrowseDir(strings.TrimSpace(in.Sub)); err == nil && cleanParent != "" {
			sub = cleanParent + "/" + name
		}
	}
	if sub == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请提供新文件夹名称"})
		return
	}
	if strings.Contains(sub, "..") {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "子目录不合法"})
		return
	}
	_, dst, rel, err := s.resolveBrowseDirs(browseDirsInput{Root: in.Root, Sub: sub})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := os.MkdirAll(dst, 0o700); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": filepath.ToSlash(rel), "abs_path": dst, "host_path": hostPathFor(dst, hostMounts())})
}
