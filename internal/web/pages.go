// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"github.com/1368129224/reelmark/internal/config"
	"net/http"
)

// handleRootPage sends phones to the PWA view and desktops to the workspace.
func (s *Server) handleRootPage(w http.ResponseWriter, r *http.Request) {
	if isMobileUA(r) {
		http.Redirect(w, r, s.u("/m"), http.StatusFound)
		return
	}
	http.Redirect(w, r, s.u("/files"), http.StatusFound)
}

func (s *Server) handleFilesPage(w http.ResponseWriter, _ *http.Request) {
	cfg := s.Config()
	s.render(w, http.StatusOK, "files.html", map[string]any{"Base": s.u(""), "Sources": cfg.Sources, "Theme": cfg.UI.Theme})
}

func (s *Server) handleOrganizePage(w http.ResponseWriter, _ *http.Request) {
	cfg := s.Config()
	s.render(w, http.StatusOK, "organize.html", map[string]any{"Base": s.u(""), "Theme": cfg.UI.Theme, "Sources": cfg.Sources, "Targets": cfg.Targets, "Template": firstTemplate(cfg.Targets)})
}

func firstTemplate(ts []config.Target) string {
	if len(ts) > 0 && ts[0].Template != "" {
		return ts[0].Template
	}
	return config.DefaultTemplate
}

func (s *Server) handleSettingsPage(w http.ResponseWriter, _ *http.Request) {
	cfg := s.Config()
	s.render(w, http.StatusOK, "settings.html", map[string]any{"Base": s.u(""), "Theme": cfg.UI.Theme})
}

func (s *Server) handleMobilePage(w http.ResponseWriter, _ *http.Request) {
	cfg := s.Config()
	s.render(w, http.StatusOK, "mobile.html", map[string]any{"Base": s.u(""), "Theme": cfg.UI.Theme})
}
