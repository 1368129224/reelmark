// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package transcode

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/1368129224/reelmark/internal/config"
)

const (
	hlsPrefetchAhead   = 6               // keep up to 6 segments transcoded ahead of playback
	hlsForwardWaitSpan = 4               // wait for running worker if requested segment is within +4
	hlsIdleTimeout     = 90 * time.Second
	hlsSegmentTimeout  = 45 * time.Second
)

type hlsKey struct {
	mediaID int64
	profile string
}

// HLSManager coordinates on-demand real-time HLS VOD sessions with seek-restart,
// SIGSTOP/SIGCONT prefetch throttling, and VAAPI hardware acceleration + fallback.
type HLSManager struct {
	baseDir string
	cfgFn   func() *config.Config
	absFn   func(mediaID int64) (string, float64, error)

	mu       sync.Mutex
	sessions map[hlsKey]*hlsSession
	seq      atomic.Uint64
	ctxVal   atomic.Value // stores contextHolder{ctx}
}

type contextHolder struct {
	ctx context.Context
}

type hlsWorker struct {
	id            uint64
	startSeg      int
	produced      int // highest completed segment index from this worker (-1 if none)
	mode          HWMode
	cmd           *exec.Cmd
	cancel        context.CancelFunc
	paused        bool
	killedForSeek bool
	done          chan struct{}
	err           error
	errMsg        string
}

type hlsSession struct {
	key        hlsKey
	src        string
	dir        string
	probe      MediaProbe
	segDur     int
	numSegs    int
	modes      []HWMode
	modeIdx    int
	lastAccess time.Time
	goalSeg    int

	mu      sync.Mutex
	worker  *hlsWorker
	nextWID uint64
	closed  bool
}

func NewHLSManager(cacheDir string, cfgFn func() *config.Config, absFn func(int64) (string, float64, error)) *HLSManager {
	h := &HLSManager{
		baseDir:  filepath.Join(cacheDir, "hls"),
		cfgFn:    cfgFn,
		absFn:    absFn,
		sessions: map[hlsKey]*hlsSession{},
	}
	h.ctxVal.Store(contextHolder{ctx: context.Background()})
	return h
}

func (h *HLSManager) parentContext() context.Context {
	if v, ok := h.ctxVal.Load().(contextHolder); ok && v.ctx != nil {
		return v.ctx
	}
	return context.Background()
}

func (h *HLSManager) Start(ctx context.Context) {
	if ctx != nil {
		h.ctxVal.Store(contextHolder{ctx: ctx})
	} else {
		ctx = context.Background()
	}
	// Clear leftover temp HLS segments from previous runs.
	_ = os.RemoveAll(h.baseDir)
	go h.reapLoop(ctx)
}

func (h *HLSManager) reapLoop(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			h.CloseAll()
			return
		case <-ticker.C:
			h.reapIdle()
		}
	}
}

func (h *HLSManager) reapIdle() {
	now := time.Now()
	var expired []*hlsSession
	h.mu.Lock()
	for k, s := range h.sessions {
		s.mu.Lock()
		idle := now.Sub(s.lastAccess) > hlsIdleTimeout
		s.mu.Unlock()
		if idle {
			expired = append(expired, s)
			delete(h.sessions, k)
		}
	}
	h.mu.Unlock()
	for _, s := range expired {
		s.close()
	}
}

func (h *HLSManager) CloseAll() {
	h.mu.Lock()
	all := make([]*hlsSession, 0, len(h.sessions))
	for k, s := range h.sessions {
		all = append(all, s)
		delete(h.sessions, k)
	}
	h.mu.Unlock()
	for _, s := range all {
		s.close()
	}
}

func (h *HLSManager) Stop(mediaID int64, profile string) {
	k := hlsKey{mediaID: mediaID, profile: profile}
	h.mu.Lock()
	s, ok := h.sessions[k]
	if ok {
		delete(h.sessions, k)
	}
	h.mu.Unlock()
	if ok {
		s.close()
	}
}

func (h *HLSManager) validateAndConfig(profile string) (config.TranscodeConfig, Profile, error) {
	cfg := h.cfgFn().Transcode
	if !cfg.Enabled {
		return cfg, Profile{}, errors.New("转码功能未开启，请在设置中启用 transcode.enabled")
	}
	p, ok := Profiles[profile]
	if !ok {
		return cfg, Profile{}, fmt.Errorf("不支持的转码档位: %s（可选 540p/720p/1080p）", profile)
	}
	ffmpeg := cfg.FFmpeg
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	if _, err := exec.LookPath(ffmpeg); err != nil {
		return cfg, Profile{}, errors.New("找不到 ffmpeg：" + ffmpeg)
	}
	if cfg.SegmentSeconds < 2 || cfg.SegmentSeconds > 10 {
		cfg.SegmentSeconds = 4
	}
	return cfg, p, nil
}

func isAudioOnlyExt(src string) bool {
	switch strings.ToLower(filepath.Ext(src)) {
	case ".mp3", ".m4a", ".aac", ".ogg", ".oga", ".opus", ".flac", ".wav":
		return true
	}
	return false
}

func (h *HLSManager) getOrCreateSession(ctx context.Context, mediaID int64, profile string) (*hlsSession, config.TranscodeConfig, Profile, error) {
	cfg, prof, err := h.validateAndConfig(profile)
	if err != nil {
		return nil, cfg, prof, err
	}
	k := hlsKey{mediaID: mediaID, profile: profile}
	h.mu.Lock()
	if s, ok := h.sessions[k]; ok {
		s.mu.Lock()
		if !s.closed {
			s.lastAccess = time.Now()
			s.mu.Unlock()
			h.mu.Unlock()
			return s, cfg, prof, nil
		}
		s.mu.Unlock()
		delete(h.sessions, k)
	}
	h.mu.Unlock()

	src, fallbackDur, err := h.absFn(mediaID)
	if err != nil {
		return nil, cfg, prof, err
	}
	if isAudioOnlyExt(src) {
		return nil, cfg, prof, errors.New("纯音频文件无需视频转码，请使用原画直连播放")
	}
	ffmpegBin := cfg.FFmpeg
	if ffmpegBin == "" {
		ffmpegBin = "ffmpeg"
	}
	probe, err := ProbeMedia(ctx, ffmpegBin, src)
	if err != nil {
		if fallbackDur <= 0 {
			return nil, cfg, prof, err
		}
		probe = MediaProbe{Duration: fallbackDur, HasAudio: true}
	} else if probe.VideoCodec == "" {
		return nil, cfg, prof, errors.New("该媒体不含视频轨，请使用原画直连播放")
	}
	if probe.Duration <= 0 {
		probe.Duration = fallbackDur
	}
	if probe.Duration <= 0 {
		return nil, cfg, prof, errors.New("无法获取视频时长，无法生成 HLS 播放列表")
	}

	segDur := cfg.SegmentSeconds
	numSegs := int(math.Ceil(probe.Duration / float64(segDur)))
	if numSegs < 1 {
		numSegs = 1
	}
	if numSegs > 1 {
		rem := probe.Duration - float64((numSegs-1)*segDur)
		if rem < 0.2 {
			numSegs--
		}
	}

	// Unique session instance directory eliminates os.RemoveAll race against concurrent session recreation.
	instID := h.seq.Add(1)
	dir := filepath.Join(h.baseDir, strconv.FormatInt(mediaID, 10), fmt.Sprintf("%s-%d", profile, instID))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, cfg, prof, err
	}

	modes := CandidateHWModes(ctx, cfg.HWAccel, ffmpegBin, cfg.VAAPIDevice, probe)
	sess := &hlsSession{
		key:        k,
		src:        src,
		dir:        dir,
		probe:      probe,
		segDur:     segDur,
		numSegs:    numSegs,
		modes:      modes,
		lastAccess: time.Now(),
	}

	h.mu.Lock()
	if existing, ok := h.sessions[k]; ok {
		existing.mu.Lock()
		if !existing.closed {
			existing.lastAccess = time.Now()
			existing.mu.Unlock()
			h.mu.Unlock()
			_ = os.RemoveAll(dir)
			return existing, cfg, prof, nil
		}
		existing.mu.Unlock()
	}
	h.sessions[k] = sess
	h.mu.Unlock()
	return sess, cfg, prof, nil
}

// Playlist generates an instant complete VOD m3u8 playlist without waiting for transcoding.
func (h *HLSManager) Playlist(ctx context.Context, mediaID int64, profile string) (string, error) {
	sess, _, _, err := h.getOrCreateSession(ctx, mediaID, profile)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("#EXTM3U\n")
	b.WriteString("#EXT-X-VERSION:3\n")
	fmt.Fprintf(&b, "#EXT-X-TARGETDURATION:%d\n", sess.segDur+1)
	b.WriteString("#EXT-X-MEDIA-SEQUENCE:0\n")
	b.WriteString("#EXT-X-PLAYLIST-TYPE:VOD\n")
	for i := 0; i < sess.numSegs; i++ {
		dur := float64(sess.segDur)
		if i == sess.numSegs-1 {
			rem := sess.probe.Duration - float64(i*sess.segDur)
			if rem > 0.1 {
				dur = rem
			}
		}
		fmt.Fprintf(&b, "#EXTINF:%.3f,\n", dur)
		fmt.Fprintf(&b, "seg-%05d.ts\n", i)
	}
	b.WriteString("#EXT-X-ENDLIST\n")
	return b.String(), nil
}

// Segment returns the local path to a ready MPEG-TS segment, starting or seeking FFmpeg on demand.
func (h *HLSManager) Segment(ctx context.Context, mediaID int64, profile string, segIdx int) (string, error) {
	sess, cfg, prof, err := h.getOrCreateSession(ctx, mediaID, profile)
	if err != nil {
		return "", err
	}
	if segIdx < 0 || segIdx >= sess.numSegs {
		return "", fmt.Errorf("分片索引越界: %d (总数 %d)", segIdx, sess.numSegs)
	}

	segPath := sess.segPath(segIdx)
	sess.touch(segIdx)

	if regularFileExists(segPath) {
		return segPath, nil
	}

	waitCtx, cancel := context.WithTimeout(ctx, hlsSegmentTimeout)
	defer cancel()

	for {
		w, err := h.ensureWorkerFor(sess, cfg, prof, segIdx)
		if err != nil {
			return "", err
		}
		ready, killedForSeek, workerErr := sess.waitForSegment(waitCtx, w, segIdx)
		if ready {
			return segPath, nil
		}
		if waitCtx.Err() != nil {
			return "", waitCtx.Err()
		}
		if killedForSeek {
			// Another request seeked the session; loop to attach or spawn at segIdx without downgrading VAAPI!
			continue
		}
		if workerErr != nil {
			if sess.advanceFallbackMode(w.mode) {
				continue
			}
			return "", workerErr
		}
	}
}

func (s *hlsSession) segPath(idx int) string {
	return filepath.Join(s.dir, fmt.Sprintf("seg-%05d.ts", idx))
}

func (s *hlsSession) touch(segIdx int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastAccess = time.Now()
	target := segIdx + hlsPrefetchAhead
	if target >= s.numSegs {
		target = s.numSegs - 1
	}
	if target > s.goalSeg {
		s.goalSeg = target
	}
	if s.worker != nil && s.worker.paused && s.worker.produced < s.goalSeg {
		resumeProc(s.worker.cmd)
		s.worker.paused = false
	}
	// Sliding-window segment cleanup: prune segments far behind current playback (> 24 segments behind)
	// so multi-hour sessions never exhaust container tmpfs/disk.
	if segIdx > 24 {
		cutoff := segIdx - 24
		for old := max(0, cutoff-8); old < cutoff; old++ {
			_ = os.Remove(s.segPath(old))
		}
	}
}

func (s *hlsSession) advanceFallbackMode(failedMode HWMode) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.modeIdx < len(s.modes)-1 && s.modes[s.modeIdx] == failedMode {
		s.modeIdx++
		return true
	}
	return false
}

func (h *HLSManager) ensureWorkerFor(s *hlsSession, cfg config.TranscodeConfig, prof Profile, segIdx int) (*hlsWorker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errors.New("转码会话已关闭")
	}
	target := segIdx + hlsPrefetchAhead
	if target >= s.numSegs {
		target = s.numSegs - 1
	}
	s.goalSeg = target
	s.lastAccess = time.Now()

	if w := s.worker; w != nil {
		select {
		case <-w.done:
			s.worker = nil
		default:
			cur := w.produced
			if cur < w.startSeg-1 {
				cur = w.startSeg - 1
			}
			if segIdx >= w.startSeg && segIdx <= cur+hlsForwardWaitSpan {
				if w.paused {
					resumeProc(w.cmd)
					w.paused = false
				}
				return w, nil
			}
			// Out-of-window seek: mark intentional preemption before killing so waiters do not downgrade HWAccel.
			w.killedForSeek = true
			if w.paused {
				resumeProc(w.cmd)
				w.paused = false
			}
			w.cancel()
			killProcGroup(w.cmd)
			s.worker = nil
		}
	}

	mode := HWModeNone
	if s.modeIdx < len(s.modes) {
		mode = s.modes[s.modeIdx]
	}
	w, err := h.startWorkerLocked(s, cfg, prof, segIdx, mode)
	if err != nil {
		return nil, err
	}
	s.worker = w
	return w, nil
}

func (h *HLSManager) startWorkerLocked(s *hlsSession, cfg config.TranscodeConfig, prof Profile, startSeg int, mode HWMode) (*hlsWorker, error) {
	bin := cfg.FFmpeg
	if bin == "" {
		bin = "ffmpeg"
	}
	startSec := float64(startSeg * s.segDur)
	preInput, videoOut := BuildVideoArgs(mode, cfg.VAAPIDevice, prof, s.probe)

	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}
	args = append(args, preInput...)
	if startSeg > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.3f", startSec))
	}
	args = append(args, "-i", s.src, "-map", "0:v:0")
	if s.probe.HasAudio {
		args = append(args, "-map", "0:a:0?")
	}
	args = append(args, videoOut...)
	args = append(args,
		"-force_key_frames", fmt.Sprintf("expr:gte(t,n_forced*%d)", s.segDur),
		"-sc_threshold", "0",
	)
	if s.probe.HasAudio {
		args = append(args, "-c:a", "aac", "-ac", "2", "-b:a", "96k")
	} else {
		args = append(args, "-an")
	}
	if startSeg > 0 {
		args = append(args, "-output_ts_offset", fmt.Sprintf("%.3f", startSec))
	}
	args = append(args,
		"-sn",
		"-f", "hls",
		"-start_number", strconv.Itoa(startSeg),
		"-hls_time", strconv.Itoa(s.segDur),
		"-hls_list_size", "0",
		"-hls_flags", "temp_file+split_by_time",
		"-hls_segment_type", "mpegts",
		"-hls_segment_filename", filepath.Join(s.dir, "seg-%05d.ts"),
		filepath.Join(s.dir, fmt.Sprintf("worker-%d.m3u8", s.nextWID+1)),
	)

	// Read parent context atomically without acquiring h.mu while holding s.mu (eliminates AB-BA deadlock).
	wctx, cancel := context.WithCancel(h.parentContext())
	cmd := exec.CommandContext(wctx, bin, args...) // #nosec G204 -- operator binary, fixed args
	setupProcGroup(cmd)
	errBuf := &limitedBuffer{limit: 4096}
	cmd.Stderr = errBuf

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("启动实时转码失败: %w", err)
	}

	s.nextWID++
	w := &hlsWorker{
		id:       s.nextWID,
		startSeg: startSeg,
		produced: startSeg - 1,
		mode:     mode,
		cmd:      cmd,
		cancel:   cancel,
		done:     make(chan struct{}),
	}

	go func() {
		defer close(w.done)
		defer cancel()

		waitDone := make(chan error, 1)
		go func() { waitDone <- cmd.Wait() }()

		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case err := <-waitDone:
				s.mu.Lock()
				w.err = err
				if err != nil {
					msg := strings.TrimSpace(errBuf.String())
					if msg == "" {
						msg = err.Error()
					}
					w.errMsg = msg
				}
				s.mu.Unlock()
				return
			case <-ticker.C:
				s.updateWorkerProgressAndThrottle(w)
			}
		}
	}()

	return w, nil
}

func (s *hlsSession) updateWorkerProgressAndThrottle(w *hlsWorker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.worker != w {
		return
	}
	next := w.produced + 1
	for next < s.numSegs && regularFileExists(s.segPath(next)) {
		w.produced = next
		next++
	}
	if !w.paused && w.produced >= s.goalSeg && w.produced < s.numSegs-1 {
		pauseProc(w.cmd)
		w.paused = true
	} else if w.paused && w.produced < s.goalSeg {
		resumeProc(w.cmd)
		w.paused = false
	}
}

func (s *hlsSession) waitForSegment(ctx context.Context, w *hlsWorker, segIdx int) (ready bool, killedForSeek bool, err error) {
	segPath := s.segPath(segIdx)
	ticker := time.NewTicker(60 * time.Millisecond)
	defer ticker.Stop()
	for {
		if regularFileExists(segPath) {
			return true, false, nil
		}
		select {
		case <-ctx.Done():
			return false, false, ctx.Err()
		case <-w.done:
			if regularFileExists(segPath) {
				return true, false, nil
			}
			s.mu.Lock()
			seekKill := w.killedForSeek
			closed := s.closed
			msg := w.errMsg
			werr := w.err
			s.mu.Unlock()
			if closed {
				return false, false, errors.New("转码会话已关闭")
			}
			if seekKill {
				return false, true, nil
			}
			if msg != "" {
				return false, false, fmt.Errorf("实时转码失败 (%s): %s", w.mode, msg)
			}
			if werr != nil {
				return false, false, fmt.Errorf("实时转码退出 (%s): %w", w.mode, werr)
			}
			return false, false, fmt.Errorf("分片 %d 未生成", segIdx)
		case <-ticker.C:
			if regularFileExists(segPath) {
				return true, false, nil
			}
		}
	}
}

func (s *hlsSession) close() {
	s.mu.Lock()
	s.closed = true
	w := s.worker
	if w != nil && w.paused {
		resumeProc(w.cmd)
		w.paused = false
	}
	s.worker = nil
	s.mu.Unlock()
	if w != nil {
		w.cancel()
		killProcGroup(w.cmd)
		<-w.done
	}
	_ = os.RemoveAll(s.dir)
}
