// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package web

import (
	"context"
	"net/http"

	"github.com/1368129224/reelmark/internal/api"
	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/organize"
	"github.com/1368129224/reelmark/internal/scan"
	"github.com/1368129224/reelmark/internal/store"
	"github.com/1368129224/reelmark/internal/webui"
)

// Options configures the composed HTTP server (backend API + optional static Web UI).
type Options struct {
	ConfigPath string
	DataDir    string
	Version    string
	CacheDir   string
	APIOnly    bool
	WebDir     string
}

// Server composes the decoupled backend API server with the optional static Web UI host.
type Server struct {
	api *api.Server
	ui  *webui.Handler
	mux *http.ServeMux
}

func New(opts Options, db *store.Store, cfg *config.Config) (*Server, error) {
	apiSrv, err := api.New(api.Options{
		ConfigPath: opts.ConfigPath,
		DataDir:    opts.DataDir,
		Version:    opts.Version,
		CacheDir:   opts.CacheDir,
	}, db, cfg)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	apiSrv.Mount(mux)

	var ui *webui.Handler
	if !opts.APIOnly {
		ui, err = webui.New(apiSrv, webui.Options{Dir: opts.WebDir})
		if err != nil {
			apiSrv.Close()
			return nil, err
		}
		ui.Mount(mux)
	}
	return &Server{api: apiSrv, ui: ui, mux: mux}, nil
}

func (s *Server) API() *api.Server                  { return s.api }
func (s *Server) Scanner() *scan.Manager            { return s.api.Scanner() }
func (s *Server) Organizer() *organize.Engine       { return s.api.Organizer() }
func (s *Server) DB() *store.Store                  { return s.api.DB() }
func (s *Server) Config() *config.Config            { return s.api.Config() }
func (s *Server) Close()                            { s.api.Close() }
func (s *Server) StartBackground(c context.Context) { s.api.StartBackground(c) }
func (s *Server) Handler() http.Handler             { return s.api.WrapMiddleware(s.mux) }
