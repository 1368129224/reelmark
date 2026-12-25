// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import "net/http"

func (s *Server) handleFilesPage(w http.ResponseWriter, _ *http.Request) {
	cfg := s.Config()
	s.render(w, http.StatusOK, "files.html", map[string]any{"Base": s.u(""), "Sources": cfg.Sources, "Theme": cfg.UI.Theme})
}
