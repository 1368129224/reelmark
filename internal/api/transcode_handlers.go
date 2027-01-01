// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/1368129224/reelmark/internal/store"
	"github.com/1368129224/reelmark/internal/transcode"
)

func (s *Server) transcodeInput(mediaID int64) (string, float64, error) {
	m, err := s.db.GetMedia(context.Background(), mediaID)
	if err != nil {
		return "", 0, err
	}
	p, err := s.mediaAbs(m)
	if err != nil {
		return "", 0, err
	}
	st, err := os.Stat(p) // #nosec G304 -- SafeJoin verified
	if err != nil || !st.Mode().IsRegular() {
		return "", 0, errors.New("源文件不存在")
	}
	return p, m.Duration, nil
}

func (s *Server) handleTranscodeStart(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	var body struct {
		Profile string `json:"profile"`
		Force   bool   `json:"force"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}
	if body.Profile == "" {
		body.Profile = "720p"
	}
	t, err := s.transcoder.Trigger(r.Context(), m.ID, body.Profile, body.Force)
	if err != nil {
		status := http.StatusBadRequest
		if err.Error() == "转码功能未开启，请在设置中启用 transcode.enabled" || strings.HasPrefix(err.Error(), "找不到 ffmpeg") {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "transcode": t})
}

func (s *Server) handleTranscodeStatus(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	profile := r.URL.Query().Get("profile")
	if profile == "" {
		profile = "720p"
	}
	if _, ok := transcode.Profiles[profile]; !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "不支持的转码档位"})
		return
	}
	t, err := s.transcoder.Status(m.ID, profile)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "none", "profile": profile, "progress": 0})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) serveTranscodeVariant(w http.ResponseWriter, r *http.Request, m store.Media, profile string) {
	if _, ok := transcode.Profiles[profile]; !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "不支持的转码档位"})
		return
	}
	t, err := s.transcoder.Status(m.ID, profile)
	if err != nil {
		st := "none"
		if !errors.Is(err, store.ErrNotFound) {
			st = "error"
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "转码版本尚未生成", "status": st})
		return
	}
	if t.Status != "done" {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "转码版本尚未就绪", "status": t.Status, "progress": t.Progress})
		return
	}
	f, err := os.Open(t.OutPath) // #nosec G304 -- path generated in cache dir
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	s.transcoder.TouchVariant(t.OutPath)
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("ETag", fmt.Sprintf(`"tc-%s-%x-%x"`, profile, st.Size(), st.ModTime().UnixNano()))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": profile + ".mp4"}))
	http.ServeContent(w, r, filepath.Base(t.OutPath), st.ModTime(), f)
}

func (s *Server) handleTranscodeCapabilities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.transcoder.Capabilities(r.Context()))
}

func transcodeHTTPStatus(err error) int {
	if err == nil {
		return http.StatusOK
	}
	msg := err.Error()
	if strings.Contains(msg, "转码功能未开启") || strings.HasPrefix(msg, "找不到 ffmpeg") || strings.HasPrefix(msg, "找不到 ffprobe") {
		return http.StatusConflict
	}
	if strings.Contains(msg, "不支持的转码档位") || strings.Contains(msg, "分片索引越界") {
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func (s *Server) handleHLSPlaylist(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	profile := r.PathValue("profile")
	if profile == "" {
		profile = "720p"
	}
	m3u8, err := s.transcoder.HLS().Playlist(r.Context(), m.ID, profile)
	if err != nil {
		writeJSON(w, transcodeHTTPStatus(err), map[string]any{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(m3u8))
}

func parseHLSSegmentIndex(name string) (int, bool) {
	if !strings.HasPrefix(name, "seg-") || !strings.HasSuffix(name, ".ts") {
		return 0, false
	}
	raw := strings.TrimSuffix(strings.TrimPrefix(name, "seg-"), ".ts")
	if raw == "" || len(raw) > 8 {
		return 0, false
	}
	idx, err := strconv.Atoi(raw)
	if err != nil || idx < 0 {
		return 0, false
	}
	return idx, true
}

func (s *Server) handleHLSSegment(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	profile := r.PathValue("profile")
	segIdx, valid := parseHLSSegmentIndex(r.PathValue("segment"))
	if !valid {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "无效的分片名称"})
		return
	}
	segPath, err := s.transcoder.HLS().Segment(r.Context(), m.ID, profile, segIdx)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		writeJSON(w, transcodeHTTPStatus(err), map[string]any{"error": err.Error()})
		return
	}
	f, err := os.Open(segPath) // #nosec G304 -- path generated in cache dir
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "video/mp2t")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, filepath.Base(segPath), st.ModTime(), f)
}

func (s *Server) handleHLSStop(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mediaFromPath(w, r)
	if !ok {
		return
	}
	profile := r.PathValue("profile")
	if _, ok := transcode.Profiles[profile]; !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "不支持的转码档位"})
		return
	}
	s.transcoder.HLS().Stop(m.ID, profile)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
