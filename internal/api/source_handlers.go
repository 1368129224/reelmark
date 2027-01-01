// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"encoding/json"
	"net/http"
)

func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	stats, err := s.db.SourceStats(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleTags(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 100
	_ = intParam(q.Get("limit"), &limit)
	tags, err := s.db.ListTags(r.Context(), q.Get("source"), limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": tags})
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source string `json:"source"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body)
	cfg := s.Config()
	id, err := s.scanner.Trigger(cfg.Sources, s.baseDir, body.Source, cfg.Scan, cfg.Scan.FollowSymlinks)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"scan_id": id})
}

func (s *Server) handleScanStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.scanner.Status())
}

func (s *Server) handleBrowse(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := 1, 200
	_ = intParam(q.Get("page"), &page)
	_ = intParam(q.Get("page_size"), &size)
	dirPath, derr := cleanBrowseDir(q.Get("path"))
	if derr != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": derr.Error()})
		return
	}
	res, err := s.db.Browse(r.Context(), storeBrowseParams(q.Get("source"), dirPath, q.Get("q"), q.Get("filter"), q.Get("sort"), q.Get("dir"), page, size, s.Config().Organize.KeepOrganizedInList))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func intParam(s string, dst *int) error {
	if s == "" {
		return nil
	}
	n, err := parseInt(s)
	if err == nil {
		*dst = n
	}
	return err
}
