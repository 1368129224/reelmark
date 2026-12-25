// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"encoding/json"
	"net/http"

	"github.com/1368129224/reelmark/internal/auth"
)

func (s *Server) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if s.currentUser(r) {
		http.Redirect(w, r, s.u("/files"), http.StatusFound)
		return
	}
	s.render(w, http.StatusOK, "login.html", map[string]any{"Base": s.u(""), "Error": ""})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if !s.auth.Allow(ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "尝试过于频繁，请稍后再试"})
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body)
	cfg := s.Config()
	ok := body.Username == cfg.Auth.Username && cfg.Auth.PasswordHash != "" && auth.VerifyPassword(cfg.Auth.PasswordHash, body.Password)
	if !ok {
		s.auth.Fail(ip)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "用户名或密码错误"})
		return
	}
	s.auth.Success(ip)
	s.setSession(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "username": body.Username})
}

func (s *Server) handleLogout(w http.ResponseWriter, _ *http.Request) {
	s.clearSession(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"username": s.Config().Auth.Username})
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误"})
		return
	}
	cfg := s.Config()
	if !auth.VerifyPassword(cfg.Auth.PasswordHash, body.Old) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "旧密码不正确"})
		return
	}
	hash, err := auth.HashPassword(body.New)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	next := *cfg
	next.Auth.PasswordHash = hash
	if err := s.SaveConfig(&next); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "保存失败: " + err.Error()})
		return
	}
	s.setSession(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
