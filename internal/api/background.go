// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"context"
	"time"
)

func parseScanInterval(raw string) time.Duration {
	if raw == "" || raw == "0" {
		return 0
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < time.Minute {
		return 0
	}
	return d
}

// StartBackground runs optional startup scan, hot-reloadable periodic scans, and tombstone/throttle housekeeping.
func (s *Server) StartBackground(ctx context.Context) {
	s.scanner.SetContext(ctx)
	cfg := s.Config()
	if cfg.Scan.OnStart && len(cfg.Sources) > 0 {
		_, _ = s.scanner.Trigger(cfg.Sources, s.baseDir, "", cfg.Scan, cfg.Scan.FollowSymlinks)
	}
	_, _ = s.db.PurgeOldDeleted(ctx, 30*24*time.Hour)

	go func() {
		var ticker *time.Ticker
		var tickC <-chan time.Time
		applyInterval := func(d time.Duration) {
			if ticker != nil {
				ticker.Stop()
				ticker = nil
				tickC = nil
			}
			if d >= time.Minute {
				ticker = time.NewTicker(d)
				tickC = ticker.C
			}
		}
		applyInterval(parseScanInterval(s.Config().Scan.Interval))
		defer func() {
			if ticker != nil {
				ticker.Stop()
			}
		}()

		housekeep := time.NewTicker(30 * time.Minute)
		defer housekeep.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-s.scanScheduleCh:
				applyInterval(parseScanInterval(s.Config().Scan.Interval))
			case <-tickC:
				c := s.Config()
				_, _ = s.scanner.Trigger(c.Sources, s.baseDir, "", c.Scan, c.Scan.FollowSymlinks)
			case <-housekeep.C:
				_, _ = s.db.PurgeOldDeleted(ctx, 30*24*time.Hour)
				s.pruneProgressThrottle()
			}
		}
	}()
}

func (s *Server) pruneProgressThrottle() {
	cutoff := time.Now().Add(-5 * time.Minute)
	s.progressMu.Lock()
	for id, ts := range s.progressLast {
		if ts.Before(cutoff) {
			delete(s.progressLast, id)
		}
	}
	s.progressMu.Unlock()
}
