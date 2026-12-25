// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"net/http"

	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/naming"
	"github.com/1368129224/reelmark/internal/organize"
	"github.com/1368129224/reelmark/internal/store"
)

func (s *Server) Organizer() *organize.Engine { return s.organizer }

func (s *Server) handleOrganizePreview(w http.ResponseWriter, r *http.Request) {
	var p organize.Params
	if r.Method == http.MethodPost {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&p); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
			return
		}
	} else {
		q := r.URL.Query()
		p.TargetID, p.Source, p.Dir = q.Get("target_id"), q.Get("source"), q.Get("dir")
		p.OnConflict = q.Get("on_conflict")
		if v := q.Get("min_stars"); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				p.MinStars = &n
			}
		}
		if v := q.Get("only_watched"); v != "" {
			b, err := strconv.ParseBool(v)
			if err == nil {
				p.OnlyWatched = &b
			}
		}
	}
	plan, err := s.organizer.Preview(p)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleOrganizeRun(w http.ResponseWriter, r *http.Request) {
	var p organize.Params
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}
	if s.Config().Organize.ConfirmOrganize && !p.Confirm {
		plan, err := s.organizer.Preview(p)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusConflict, map[string]any{"need_confirm": true, "count": plan.Count, "total_size": plan.TotalSize, "error": "整理前需要确认"})
		return
	}
	id, err := s.organizer.Enqueue(p)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"batch_id": id})
}

func (s *Server) handleBatches(w http.ResponseWriter, r *http.Request) {
	page, size := 1, 30
	_ = intParam(r.URL.Query().Get("page"), &page)
	_ = intParam(r.URL.Query().Get("page_size"), &size)
	list, total, err := s.db.ListBatches(r.Context(), page, size)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "total": total, "page": page, "page_size": size})
}

func (s *Server) handleBatchDetail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "无效批次 id"})
		return
	}
	b, items, err := s.db.GetBatch(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "批次不存在"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"batch": b, "items": items})
}

func (s *Server) handleBatchUndo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "无效批次 id"})
		return
	}
	restored, failed, err := s.organizer.Undo(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": len(failed) == 0, "restored": restored, "failed": failed})
}

func (s *Server) handleTargets(w http.ResponseWriter, _ *http.Request) {
	cfg := s.Config()
	out := make([]map[string]any, 0, len(cfg.Targets))
	for _, t := range cfg.Targets {
		root := configTargetPath(s.opts.ConfigPath, t.Path)
		_, err := os.Stat(root)
		out = append(out, map[string]any{
			"id": t.ID, "name": t.Name, "path": t.Path, "mode": t.Mode, "on_conflict": t.OnConflict,
			"template": t.Template, "subdir_template": t.SubdirTemplate, "exists": err == nil, "root": root,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func configTargetPath(configPath, p string) string { return config.ResolvePath(configPath, p) }

func (s *Server) handleTargetMkdir(w http.ResponseWriter, r *http.Request) {
	cfg := s.Config()
	t, ok := cfg.Target(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "目标不存在"})
		return
	}
	var body struct {
		Subdir string `json:"subdir"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}
	sub, err := naming.SanitizeSubdir(body.Subdir)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "子目录不合法"})
		return
	}
	root := configTargetPath(s.opts.ConfigPath, t.Path)
	dst := root
	if sub != "" {
		dst, err = naming.SafeJoin(root, sub)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
	}
	if err := os.MkdirAll(dst, 0o700); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": sub, "abs_path": dst})
}

func (s *Server) deleteMediaFile(ctx context.Context, m store.Media) error {
	p, err := s.mediaAbs(m)
	if err != nil {
		return err
	}
	st, err := os.Lstat(p) // #nosec G304 -- SafeJoin confined
	if err != nil {
		if os.IsNotExist(err) {
			_ = s.db.MarkDeleted(ctx, m.ID, "", "deleted")
			return nil
		}
		return err
	}
	if !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
		return errors.New("只能删除普通文件")
	}
	if err := os.Remove(p); err != nil {
		return err
	}
	_ = s.db.MarkDeleted(ctx, m.ID, m.OrganizedTo, "deleted")
	s.db.Auditf(ctx, "delete_file", "id=%d rel=%q size=%d", m.ID, m.SourceID+":"+m.RelPath, st.Size())
	s.appendAuditLog("delete_file", map[string]any{"id": m.ID, "source": m.SourceID, "rel_path": m.RelPath, "size": st.Size()})
	return nil
}

func (s *Server) appendAuditLog(action string, fields map[string]any) {
	fields["ts"] = time.Now().Format(time.RFC3339)
	fields["action"] = action
	b, _ := json.Marshal(fields)
	p := filepath.Join(s.opts.DataDir, "reelmark.log")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) // #nosec G304
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()
}

func (s *Server) handleDeleteMedia(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	if s.Config().UI.ConfirmDelete && r.URL.Query().Get("confirm") != "1" {
		writeJSON(w, http.StatusConflict, map[string]any{"need_confirm": true, "count": 1, "total_size": m.Size, "names": []string{m.Name}})
		return
	}
	if err := s.deleteMediaFile(r.Context(), m); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": 1})
}

func isOrganizeAction(a string) bool { return strings.TrimSpace(a) == "organize" }

func (s *Server) handleTargetSubdirs(w http.ResponseWriter, r *http.Request) {
	cfg := s.Config()
	t, ok := cfg.Target(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "目标不存在"})
		return
	}
	rel, err := cleanBrowseDir(r.URL.Query().Get("path"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	root := configTargetPath(s.opts.ConfigPath, t.Path)
	abs, err := naming.SafeJoin(root, rel)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	entries, err := os.ReadDir(abs) // #nosec G304 -- SafeJoin confined to configured target root
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "读取目录失败: " + err.Error()})
		return
	}
	type dirEntry struct {
		Name    string `json:"name"`
		Path    string `json:"path"`
		AbsPath string `json:"abs_path"`
	}
	dirs := []dirEntry{}
	for _, e := range entries {
		if len(dirs) >= 1000 {
			break
		}
		// Only real directories; skip symlinks so browsing never leaves the target root.
		if e.Type()&os.ModeSymlink != 0 || !e.IsDir() {
			continue
		}
		relDir := e.Name()
		absDir := filepath.Join(abs, e.Name())
		if rel != "" {
			relDir = rel + "/" + e.Name()
		}
		dirs = append(dirs, dirEntry{Name: e.Name(), Path: filepath.ToSlash(relDir), AbsPath: absDir})
	}
	sort.Slice(dirs, func(i, j int) bool { return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name) })
	parent := path.Dir(rel)
	if rel == "" || parent == "." {
		parent = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"target_id": t.ID, "path": rel, "abs_path": abs, "parent": parent, "dirs": dirs,
	})
}
