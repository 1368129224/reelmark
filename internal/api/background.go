// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"context"
	"time"
)

// StartBackground runs optional startup and interval scans.
func (s *Server) StartBackground(ctx context.Context) {
	cfg := s.Config()
	if cfg.Scan.OnStart && len(cfg.Sources) > 0 {
		_, _ = s.scanner.Trigger(cfg.Sources, s.baseDir, "", cfg.Scan, cfg.Scan.FollowSymlinks)
	}
	interval := time.Duration(0)
	if cfg.Scan.Interval != "" && cfg.Scan.Interval != "0" {
		interval, _ = time.ParseDuration(cfg.Scan.Interval)
	}
	if interval < time.Minute {
		return
	}
	t := time.NewTicker(interval)
	go func() {
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				c := s.Config()
				_, _ = s.scanner.Trigger(c.Sources, s.baseDir, "", c.Scan, c.Scan.FollowSymlinks)
			}
		}
	}()
}
