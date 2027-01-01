// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/naming"
	"github.com/1368129224/reelmark/internal/organize"
	"github.com/1368129224/reelmark/internal/store"
	"github.com/1368129224/reelmark/internal/transcode"
)

var mediaMIME = map[string]string{
	".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime",
	".mkv": "video/x-matroska", ".ts": "video/mp2t", ".avi": "video/x-msvideo", ".flv": "video/x-flv",
	".wmv": "video/x-ms-wmv", ".mpg": "video/mpeg", ".mpeg": "video/mpeg",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".ogg": "audio/ogg",
	".oga": "audio/ogg", ".opus": "audio/ogg", ".flac": "audio/flac", ".wav": "audio/wav",
}

func (s *Server) sourceRoot(sourceID string) (string, error) {
	cfg := s.Config()
	src, ok := cfg.Source(sourceID)
	if !ok || !src.Enabled {
		return "", errors.New("源不存在或未启用")
	}
	return config.ResolvePath(filepath.Join(s.baseDir, "config.toml"), src.Path), nil
}

func (s *Server) mediaAbs(m store.Media) (string, error) {
	root, err := s.sourceRoot(m.SourceID)
	if err != nil {
		return "", err
	}
	return naming.SafeJoin(root, m.RelPath)
}

func (s *Server) handleMediaGet(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleMediaThumb(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	if m.Status == "deleted" || m.Kind == "audio" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	etag := fmt.Sprintf(`"thumb-%d-%x"`, m.ID, m.Mtime)
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm == etag {
		w.Header().Set("ETag", etag)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	src, err := s.mediaAbs(m)
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	thumbPath, err := s.transcoder.Thumbs().Ensure(r.Context(), m.ID, m.Mtime, src, m.Duration)
	if err != nil {
		if errors.Is(err, transcode.ErrThumbUnavailable) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		return
	}
	f, err := os.Open(thumbPath) // #nosec G304 -- generated in cache/thumbs
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeContent(w, r, "thumb.jpg", st.ModTime(), f)
}

func (s *Server) mediaFromPath(w http.ResponseWriter, r *http.Request) (store.Media, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "无效的媒体 id"})
		return store.Media{}, false
	}
	m, err := s.db.GetMedia(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "文件不存在"})
		return store.Media{}, false
	}
	return m, true
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	if m.Status == "deleted" {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "文件已删除"})
		return
	}
	if variant := r.URL.Query().Get("variant"); variant != "" {
		s.serveTranscodeVariant(w, r, m, variant)
		return
	}
	p, err := s.mediaAbs(m)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "路径不合法"})
		return
	}
	st, err := os.Lstat(p) // #nosec G304 -- SafeJoin confined
	if err != nil || !st.Mode().IsRegular() {
		if err != nil && os.IsNotExist(err) {
			s.db.MarkMissingPath(r.Context(), m.ID)
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "源文件不存在"})
		return
	}
	f, err := os.Open(p) // #nosec G304
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "无法打开文件"})
		return
	}
	defer func() { _ = f.Close() }()
	ct := mediaMIME[strings.ToLower(m.Ext)]
	if ct == "" {
		ct = mime.TypeByExtension(m.Ext)
	}
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": m.Name}))
	w.Header().Set("Accept-Ranges", "bytes")
	var content io.ReadSeeker = f
	etagSuffix := ""
	if needsAppleHEVCCompat(r, m.Ext) {
		cacheKey := makeHEV1CacheKey(p, st.Size(), st.ModTime().UnixNano())
		if wrapped, patched := wrapAppleHEVCCached(f, st.Size(), cacheKey); patched {
			content = wrapped
			etagSuffix = "-hvc1"
		}
	}
	w.Header().Set("ETag", fmt.Sprintf(`"%x-%x%s"`, st.Size(), st.ModTime().UnixNano(), etagSuffix))
	w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
	http.ServeContent(w, r, m.Name, st.ModTime(), content)
}

func (s *Server) handleRating(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	var body struct {
		Stars int `json:"stars"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil || body.Stars < 0 || body.Stars > 5 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "星级必须在 0-5 之间"})
		return
	}
	if _, err := s.db.SetRating(r.Context(), []int64{m.ID}, body.Stars); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stars": body.Stars})
}

// POST /api/media/{id}/org-meta persists per-file organise fields on the server.
func (s *Server) handleOrgMeta(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	var body struct {
		Tag    string `json:"tag"`
		Name   string `json:"name"`
		Stars  *int   `json:"stars"`
		Suffix *bool  `json:"suffix"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}
	stars := m.OrgStars
	if body.Stars != nil {
		stars = *body.Stars
	}
	suffix := m.RandomSuffix
	if body.Suffix != nil {
		suffix = *body.Suffix
	}
	updated, err := s.db.SetOrgMeta(r.Context(), m.ID, body.Tag, body.Name, stars, suffix)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "org_tag": updated.OrgTag, "org_stars": updated.OrgStars,
		"title": updated.Title, "random_suffix": updated.RandomSuffix,
	})
}

func (s *Server) handleSetWatched(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	var body struct {
		Watched *bool `json:"watched"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil || body.Watched == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 watched"})
		return
	}
	cfg := s.Config()
	if _, err := s.db.SetWatched(r.Context(), []int64{m.ID}, *body.Watched, cfg.Playback.ResetProgressOnUnwatch); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "watched": *body.Watched})
}

type progressBody struct {
	Position float64 `json:"position"`
	Duration float64 `json:"duration"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Ended    bool    `json:"ended"`
	Playing  bool    `json:"playing"`
}

func (s *Server) handleProgress(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	var body progressBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil ||
		math.IsNaN(body.Position) || math.IsInf(body.Position, 0) || body.Position < 0 ||
		math.IsNaN(body.Duration) || math.IsInf(body.Duration, 0) || body.Duration < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "进度参数不合法"})
		return
	}
	if body.Width > 0 && body.Height > 0 && (m.Width == 0 || m.Height == 0) {
		_ = s.db.UpdateMediaMeta(r.Context(), m.ID, body.Duration, body.Width, body.Height)
	}
	// Server-side rate limit: at most once per second per file except state-changing events.
	cfgNow := s.Config()
	thresholdCross := false
	if !m.Watched && body.Duration > 0 {
		thresholdCross = cfgNow.Playback.WatchedThreshold == 0 && body.Playing || (cfgNow.Playback.WatchedThreshold > 0 && body.Position/body.Duration >= cfgNow.Playback.WatchedThreshold)
	}
	if !body.Ended && !thresholdCross {
		s.progressMu.Lock()
		if last, exists := s.progressLast[m.ID]; exists && time.Since(last) < 900*time.Millisecond {
			s.progressMu.Unlock()
			cur, _ := s.db.GetMedia(r.Context(), m.ID)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "watched": cur.Watched, "position": cur.Position, "throttled": true})
			return
		}
		s.progressLast[m.ID] = time.Now()
		s.progressMu.Unlock()
	}
	cfg := s.Config()
	updated, err := s.db.UpdateProgressWithDuration(r.Context(), m.ID, body.Position, body.Duration, cfg.Playback.SaveProgress, cfg.Playback.WatchedThreshold, body.Ended || (cfg.Playback.WatchedThreshold == 0 && body.Playing))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "watched": updated.Watched, "position": updated.Position})
}

func (s *Server) handleMediaDuration(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	var body struct {
		Duration float64 `json:"duration"`
		Width    int     `json:"width"`
		Height   int     `json:"height"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil || body.Duration < 0 || body.Width < 0 || body.Height < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "媒体参数不合法"})
		return
	}
	if err := s.db.UpdateMediaMeta(r.Context(), m.ID, body.Duration, body.Width, body.Height); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleBatch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs      []int64  `json:"ids"`
		Action   string   `json:"action"`
		Stars    int      `json:"stars"`
		Watched  bool     `json:"watched"`
		Confirm  bool     `json:"confirm"`
		TargetID string   `json:"target_id"`
		Tag      string   `json:"tag"`
		Names    []string `json:"names"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil || len(body.IDs) == 0 || len(body.IDs) > 5000 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "ids 不能为空（单批最多 5000）"})
		return
	}
	switch body.Action {
	case "rate":
		n, err := s.db.SetRating(r.Context(), body.IDs, body.Stars)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": n, "failed": []any{}})
	case "tag":
		tag := strings.TrimSpace(body.Tag)
		n, err := s.db.SetOrgTag(r.Context(), body.IDs, tag)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": n, "org_tag": tag})
	case "name":
		if len(body.Names) != len(body.IDs) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "names 数量需与 ids 一致"})
			return
		}
		n, err := s.db.SetOrgTitles(r.Context(), body.IDs, body.Names)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": n})
	case "watched":
		n, err := s.db.SetWatched(r.Context(), body.IDs, body.Watched, s.Config().Playback.ResetProgressOnUnwatch)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": n, "failed": []any{}})
	case "delete":
		if s.Config().UI.ConfirmDelete && !body.Confirm {
			medias := map[int64]store.Media{}
			medias, _ = s.db.MediaPaths(r.Context(), body.IDs)
			var size int64
			for _, m := range medias {
				size += m.Size
			}
			writeJSON(w, http.StatusConflict, map[string]any{"need_confirm": true, "count": len(medias), "total_size": size})
			return
		}
		deleted, failed := 0, []map[string]any{}
		for _, id := range body.IDs {
			m, err := s.db.GetMedia(r.Context(), id)
			if err != nil {
				failed = append(failed, map[string]any{"id": id, "error": "不存在"})
				continue
			}
			if err := s.deleteMediaFile(r.Context(), m); err != nil {
				failed = append(failed, map[string]any{"id": id, "error": err.Error()})
			} else {
				deleted++
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": deleted, "failed": failed})
	case "organize":
		p := organize.Params{IDs: body.IDs, TargetID: body.TargetID, Confirm: body.Confirm}
		if s.Config().Organize.ConfirmOrganize && !body.Confirm {
			plan, err := s.organizer.Preview(p)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusConflict, map[string]any{"need_confirm": true, "count": plan.Count, "total_size": plan.TotalSize})
			return
		}
		id, err := s.organizer.Enqueue(p)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "batch_id": id})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "不支持的批量操作: " + body.Action})
	}
}

func cleanBrowseDir(d string) (string, error) {
	d = strings.Trim(strings.TrimSpace(filepath.ToSlash(d)), "/")
	if d == "" || d == "." {
		return "", nil
	}
	if strings.ContainsRune(d, 0) || strings.Contains(d, "\\") {
		return "", errors.New("目录路径不合法")
	}
	for _, part := range strings.Split(d, "/") {
		if part == "" || part == "." || part == ".." {
			return "", errors.New("目录路径不合法")
		}
	}
	return path.Clean(d), nil
}
