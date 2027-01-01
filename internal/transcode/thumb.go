// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package transcode

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/1368129224/reelmark/internal/config"
)

var ErrThumbUnavailable = errors.New("thumbnail unavailable")

type thumbCall struct {
	done chan struct{}
	path string
	err  error
}

// ThumbManager extracts and caches lightweight 480px JPEG poster thumbnails on demand,
// inspired by stashapp/stash's fast-seek (-ss before -i) + fallback cover generator.
type ThumbManager struct {
	dir      string
	cfgFn    func() *config.Config
	sem      chan struct{}
	mu       sync.Mutex
	inflight map[string]*thumbCall
}

func NewThumbManager(cacheDir string, cfgFn func() *config.Config) *ThumbManager {
	return &ThumbManager{
		dir:      filepath.Join(cacheDir, "thumbs"),
		cfgFn:    cfgFn,
		sem:      make(chan struct{}, 2), // bound concurrent FFmpeg thumbnail workers
		inflight: map[string]*thumbCall{},
	}
}

func (tm *ThumbManager) cachePath(mediaID int64, mtimeNS int64) string {
	return filepath.Join(tm.dir, fmt.Sprintf("%d-%d.jpg", mediaID, mtimeNS))
}

func (tm *ThumbManager) PurgeMedia(mediaID int64) {
	prefix := strconv.FormatInt(mediaID, 10) + "-"
	entries, err := os.ReadDir(tm.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			_ = os.Remove(filepath.Join(tm.dir, e.Name()))
		}
	}
}

// Ensure returns the cached JPEG path for a video, generating it once on cache miss.
func (tm *ThumbManager) Ensure(ctx context.Context, mediaID int64, mtimeNS int64, src string, duration float64) (string, error) {
	if isAudioOnlyExt(src) {
		return "", ErrThumbUnavailable
	}
	dst := tm.cachePath(mediaID, mtimeNS)
	if st, err := os.Stat(dst); err == nil && st.Mode().IsRegular() && st.Size() > 0 {
		return dst, nil
	}

	bin := "ffmpeg"
	if tm.cfgFn != nil {
		if c := tm.cfgFn(); c != nil && strings.TrimSpace(c.Transcode.FFmpeg) != "" {
			bin = strings.TrimSpace(c.Transcode.FFmpeg)
		}
	}
	if _, err := exec.LookPath(bin); err != nil {
		return "", ErrThumbUnavailable
	}

	key := fmt.Sprintf("%d:%d", mediaID, mtimeNS)
	tm.mu.Lock()
	if call, ok := tm.inflight[key]; ok {
		tm.mu.Unlock()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-call.done:
			return call.path, call.err
		}
	}
	call := &thumbCall{done: make(chan struct{})}
	tm.inflight[key] = call
	tm.mu.Unlock()

	defer func() {
		tm.mu.Lock()
		delete(tm.inflight, key)
		close(call.done)
		tm.mu.Unlock()
	}()

	select {
	case tm.sem <- struct{}{}:
		defer func() { <-tm.sem }()
	case <-ctx.Done():
		call.err = ctx.Err()
		return "", call.err
	}

	// Re-check after acquiring semaphore.
	if st, err := os.Stat(dst); err == nil && st.Mode().IsRegular() && st.Size() > 0 {
		call.path = dst
		return dst, nil
	}
	if err := os.MkdirAll(tm.dir, 0o700); err != nil {
		call.err = err
		return "", err
	}

	// Clean older mtime thumbnails for the same mediaID.
	tm.PurgeMedia(mediaID)

	// Stash strategy: fast pre-input seek to ~20% of duration (or 1.5s if duration unknown);
	// if that produces no frame (e.g. short clip), retry from 0s.
	seekSec := 1.5
	if duration > 0 {
		if duration < 2.0 {
			seekSec = 0
		} else {
			seekSec = duration * 0.20
			if seekSec > 180 {
				seekSec = 45 // cap pre-input seek jump on huge files without index
			}
		}
	}

	tmp := fmt.Sprintf("%s.%d.tmp.jpg", dst, time.Now().UnixNano())
	defer func() { _ = os.Remove(tmp) }()

	extract := func(ss float64, fast bool) error {
		tctx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}
		if fast && ss > 0.05 {
			args = append(args, "-ss", fmt.Sprintf("%.2f", ss))
		}
		args = append(args, "-i", src)
		if !fast && ss > 0.05 {
			args = append(args, "-ss", fmt.Sprintf("%.2f", ss))
		}
		args = append(args,
			"-frames:v", "1",
			"-vf", "scale='min(480,iw)':-2",
			"-q:v", "4",
			"-f", "image2",
			tmp,
		)
		cmd := exec.CommandContext(tctx, bin, args...) // #nosec G204 -- operator binary, fixed args
		setupProcGroup(cmd)
		err := cmd.Run()
		if tctx.Err() != nil {
			killProcGroup(cmd)
		}
		if err != nil {
			return err
		}
		st, statErr := os.Stat(tmp)
		if statErr != nil || st.Size() == 0 {
			return errors.New("empty thumbnail frame")
		}
		return nil
	}

	err := extract(seekSec, true)
	if err != nil && seekSec > 0 {
		_ = os.Remove(tmp)
		err = extract(0, false)
	}
	if err != nil {
		call.err = ErrThumbUnavailable
		return "", ErrThumbUnavailable
	}
	if err := os.Rename(tmp, dst); err != nil {
		call.err = err
		return "", err
	}
	call.path = dst
	return dst, nil
}
