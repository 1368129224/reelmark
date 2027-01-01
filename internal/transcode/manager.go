// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package transcode

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/store"
)

type Profile struct {
	Name   string
	Height int
	CRF    string
}

var Profiles = map[string]Profile{
	"540p":  {Name: "540p", Height: 540, CRF: "28"},
	"720p":  {Name: "720p", Height: 720, CRF: "28"},
	"1080p": {Name: "1080p", Height: 1080, CRF: "26"},
}

type task struct {
	id       int64
	mediaID  int64
	profile  string
	src      string
	dst      string
	duration float64
}

type Manager struct {
	db       *store.Store
	cacheDir string
	cfgFn    func() *config.Config
	absFn    func(mediaID int64) (string, float64, error)
	emit     func(string, any)
	queue    chan task
	mu       sync.Mutex
	active   map[int64]bool
	rerun    map[int64]task
	hls      *HLSManager
	thumbs   *ThumbManager
}

type Capabilities struct {
	Enabled        bool   `json:"enabled"`
	HWAccel        string `json:"hwaccel"`
	VAAPIDevice    string `json:"vaapi_device"`
	VAAPIAvailable bool   `json:"vaapi_available"`
	FFmpegFound    bool   `json:"ffmpeg_found"`
	FFprobeFound   bool   `json:"ffprobe_found"`
}

func New(db *store.Store, cacheDir string, cfgFn func() *config.Config, absFn func(int64) (string, float64, error), emit func(string, any)) *Manager {
	db.MarkInterruptedTranscodes(context.Background())
	return &Manager{
		db:       db,
		cacheDir: cacheDir,
		cfgFn:    cfgFn,
		absFn:    absFn,
		emit:     emit,
		queue:    make(chan task, 256),
		active:   map[int64]bool{},
		rerun:    map[int64]task{},
		hls:      NewHLSManager(cacheDir, cfgFn, absFn),
		thumbs:   NewThumbManager(cacheDir, cfgFn),
	}
}

func (m *Manager) HLS() *HLSManager       { return m.hls }
func (m *Manager) Thumbs() *ThumbManager  { return m.thumbs }

func (m *Manager) Capabilities(ctx context.Context) Capabilities {
	cfg := m.cfgFn().Transcode
	bin := cfg.FFmpeg
	if bin == "" {
		bin = "ffmpeg"
	}
	_, ffErr := exec.LookPath(bin)
	_, fpErr := exec.LookPath(FFprobePath(bin))
	dev := cfg.VAAPIDevice
	if dev == "" {
		dev = "/dev/dri/renderD128"
	}
	hw := cfg.HWAccel
	if hw == "" {
		hw = "auto"
	}
	return Capabilities{
		Enabled:        cfg.Enabled,
		HWAccel:        hw,
		VAAPIDevice:    dev,
		VAAPIAvailable: ffErr == nil && DetectVAAPI(ctx, bin, dev),
		FFmpegFound:    ffErr == nil,
		FFprobeFound:   fpErr == nil,
	}
}

func (m *Manager) Start(ctx context.Context) {
	m.hls.Start(ctx)
	go func() {
		running := 0
		done := make(chan struct{}, 64)
		for {
			cfg := m.cfgFn().Transcode
			maxConcurrent := cfg.Concurrency
			if maxConcurrent < 1 {
				maxConcurrent = 1
			}
			if maxConcurrent > 8 {
				maxConcurrent = 8
			}
			if running >= maxConcurrent {
				select {
				case <-ctx.Done():
					return
				case <-done:
					running--
				}
				continue
			}
			select {
			case <-ctx.Done():
				return
			case <-done:
				running--
			case t := <-m.queue:
				running++
				go func(job task) { m.runOne(ctx, job); done <- struct{}{} }(t)
			}
		}
	}()
}

func (m *Manager) Status(mediaID int64, profile string) (store.Transcode, error) {
	t, err := m.db.GetTranscode(context.Background(), mediaID, profile)
	if err != nil {
		return t, err
	}
	if t.Status == "done" && !regularFileExists(t.OutPath) {
		t.Status = "stale"
	}
	return t, nil
}

// TouchVariant refreshes LRU mtime on an existing cached MP4 variant when streamed.
func (m *Manager) TouchVariant(outPath string) {
	if outPath != "" {
		now := time.Now()
		_ = os.Chtimes(outPath, now, now)
	}
}

func (m *Manager) Trigger(ctx context.Context, mediaID int64, profileName string, force bool) (store.Transcode, error) {
	cfg := m.cfgFn().Transcode
	if !cfg.Enabled {
		return store.Transcode{}, errors.New("转码功能未开启，请在设置中启用 transcode.enabled")
	}
	if _, ok := Profiles[profileName]; !ok {
		return store.Transcode{}, fmt.Errorf("不支持的转码档位: %s（可选 540p/720p/1080p）", profileName)
	}
	ffmpeg := cfg.FFmpeg
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	if _, err := exec.LookPath(ffmpeg); err != nil {
		return store.Transcode{}, errors.New("找不到 ffmpeg：" + ffmpeg)
	}
	existing, err := m.db.GetTranscode(ctx, mediaID, profileName)
	if err == nil && !force {
		if existing.Status == "done" && regularFileExists(existing.OutPath) {
			now := time.Now()
			_ = os.Chtimes(existing.OutPath, now, now)
			return existing, nil
		}
		if existing.Status == "queued" || existing.Status == "running" {
			return existing, nil
		}
	}
	src, dur, err := m.absFn(mediaID)
	if err != nil {
		return store.Transcode{}, err
	}
	if isAudioOnlyExt(src) {
		return store.Transcode{}, errors.New("纯音频文件无需视频转码，请使用原画直连播放")
	}
	out := filepath.Join(m.cacheDir, strconv.FormatInt(mediaID, 10), profileName, "out.mp4")
	row, err := m.db.UpsertTranscodeQueued(ctx, mediaID, profileName, out)
	if err != nil {
		return row, err
	}
	job := task{id: row.ID, mediaID: mediaID, profile: profileName, src: src, dst: out, duration: dur}
	enqueueNow := false
	m.mu.Lock()
	if m.active[row.ID] {
		if force {
			m.rerun[row.ID] = job
		}
	} else {
		m.active[row.ID] = true
		enqueueNow = true
	}
	m.mu.Unlock()

	if enqueueNow {
		select {
		case m.queue <- job:
		case <-ctx.Done():
			m.mu.Lock()
			delete(m.active, row.ID)
			m.mu.Unlock()
			return row, ctx.Err()
		default:
			m.mu.Lock()
			delete(m.active, row.ID)
			m.mu.Unlock()
			return row, errors.New("转码队列已满，请稍后重试")
		}
	}
	return row, nil
}

func (m *Manager) runOne(ctx context.Context, t task) {
	defer func() {
		m.mu.Lock()
		next, hasRerun := m.rerun[t.id]
		if hasRerun {
			delete(m.rerun, t.id)
		} else {
			delete(m.active, t.id)
		}
		m.mu.Unlock()
		if hasRerun && ctx.Err() == nil {
			select {
			case m.queue <- next:
			default:
				m.mu.Lock()
				delete(m.active, t.id)
				m.mu.Unlock()
			}
		}
	}()
	p := Profiles[t.profile]
	dir := filepath.Dir(t.dst)
	_ = os.MkdirAll(dir, 0o700)
	tmp := t.dst + ".part"
	_ = os.Remove(tmp)
	_ = m.db.UpdateTranscode(ctx, t.id, "running", 0, "", false)
	m.publish(t.id, t.mediaID, t.profile, "running", 0, "")

	cfg := m.cfgFn().Transcode
	bin := cfg.FFmpeg
	if bin == "" {
		bin = "ffmpeg"
	}
	probe, probeErr := ProbeMedia(ctx, bin, t.src)
	if probeErr == nil && probe.VideoCodec == "" {
		msg := "该媒体不含视频轨"
		_ = m.db.UpdateTranscode(context.Background(), t.id, "failed", 0, msg, true)
		m.publish(t.id, t.mediaID, t.profile, "failed", 0, msg)
		return
	}
	if t.duration <= 0 && probe.Duration > 0 {
		t.duration = probe.Duration
	}
	modes := CandidateHWModes(ctx, cfg.HWAccel, bin, cfg.VAAPIDevice, probe)

	var lastErr error
	var lastMsg string
	for _, mode := range modes {
		_ = os.Remove(tmp)
		lastMsg, lastErr = m.runOneMode(ctx, t, p, bin, cfg.VAAPIDevice, mode, probe, tmp)
		if lastErr == nil {
			break
		}
		if ctx.Err() != nil {
			break
		}
	}
	if lastErr != nil {
		_ = os.Remove(tmp)
		msg := strings.TrimSpace(lastMsg)
		if msg == "" {
			msg = lastErr.Error()
		}
		if len(msg) > 1500 {
			msg = msg[len(msg)-1500:]
		}
		_ = m.db.UpdateTranscode(context.Background(), t.id, "failed", 0, msg, true)
		m.publish(t.id, t.mediaID, t.profile, "failed", 0, msg)
		return
	}
	if err := os.Rename(tmp, t.dst); err != nil {
		_ = os.Remove(tmp)
		_ = m.db.UpdateTranscode(context.Background(), t.id, "failed", 0, err.Error(), true)
		m.publish(t.id, t.mediaID, t.profile, "failed", 0, err.Error())
		return
	}
	now := time.Now()
	_ = os.Chtimes(t.dst, now, now)
	_ = m.db.UpdateTranscode(context.Background(), t.id, "done", 100, "", true)
	m.publish(t.id, t.mediaID, t.profile, "done", 100, "")
	m.Cleanup(t.dst)
}

func (m *Manager) runOneMode(ctx context.Context, t task, p Profile, bin, device string, mode HWMode, probe MediaProbe, tmp string) (string, error) {
	preInput, videoOut := BuildVideoArgs(mode, device, p, probe)
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}
	args = append(args, preInput...)
	args = append(args, "-i", t.src, "-map", "0:v:0", "-map", "0:a?")
	args = append(args, videoOut...)
	args = append(args,
		"-c:a", "aac", "-b:a", "96k",
		"-movflags", "+faststart", "-progress", "pipe:1", "-f", "mp4", tmp,
	)
	ctxTimeout, cancel := context.WithTimeout(ctx, 6*time.Hour)
	defer cancel()
	cmd := exec.CommandContext(ctxTimeout, bin, args...) // #nosec G204 -- binary from operator config, fixed args
	setupProcGroup(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	errBuf := &limitedBuffer{limit: 8192}
	cmd.Stderr = errBuf
	if err := cmd.Start(); err != nil {
		return "", err
	}
	defer func() {
		if ctxTimeout.Err() != nil {
			killProcGroup(cmd)
		}
	}()
	scanner := bufio.NewScanner(stdout)
	lastEmit := time.Now()
	progress := 0.0
	for scanner.Scan() {
		line := scanner.Text()
		var micros int64
		if v, ok := strings.CutPrefix(line, "out_time_us="); ok {
			micros, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		} else if v, ok := strings.CutPrefix(line, "out_time_ms="); ok {
			micros, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		}
		if micros > 0 && t.duration > 0 {
			progress = float64(micros) / 1e6 / t.duration * 100
			if progress > 99 {
				progress = 99
			}
			if progress < 0 {
				progress = 0
			}
		}
		if time.Since(lastEmit) >= 500*time.Millisecond {
			lastEmit = time.Now()
			_ = m.db.UpdateTranscode(ctxTimeout, t.id, "running", progress, "", false)
			m.publish(t.id, t.mediaID, t.profile, "running", progress, "")
		}
	}
	err = cmd.Wait()
	return errBuf.String(), err
}

func (m *Manager) publish(id, mediaID int64, profile, status string, progress float64, errMsg string) {
	if m.emit != nil {
		m.emit("transcode", map[string]any{"id": id, "media_id": mediaID, "profile": profile, "status": status, "progress": progress, "error": errMsg})
	}
}

// Cleanup evicts least-recently-used MP4 transcode variants by individual out.mp4 mtime
// rather than parent directory creation time, protectingprotectedFile (e.g. just produced).
func (m *Manager) Cleanup(protectedPaths ...string) {
	maxBytes := int64(m.cfgFn().Transcode.CacheMaxMB) * 1024 * 1024
	if maxBytes <= 0 {
		maxBytes = 4 * 1024 * 1024 * 1024
	}
	protected := map[string]bool{}
	for _, p := range protectedPaths {
		if p != "" {
			protected[filepath.Clean(p)] = true
		}
	}
	entries, err := os.ReadDir(m.cacheDir)
	if err != nil {
		return
	}
	type variantInfo struct {
		file      string
		profDir   string
		mediaDir  string
		size      int64
		mod       time.Time
		protected bool
	}
	var variants []variantInfo
	var total int64
	for _, mediaEntry := range entries {
		if !mediaEntry.IsDir() || mediaEntry.Name() == "hls" || mediaEntry.Name() == "thumbs" {
			continue
		}
		mediaDir := filepath.Join(m.cacheDir, mediaEntry.Name())
		profEntries, err := os.ReadDir(mediaDir)
		if err != nil {
			continue
		}
		for _, pe := range profEntries {
			entryPath := filepath.Join(mediaDir, pe.Name())
			if !pe.IsDir() {
				if st, err := pe.Info(); err == nil && st.Mode().IsRegular() {
					sz := st.Size()
					total += sz
					variants = append(variants, variantInfo{
						file:      entryPath,
						profDir:   entryPath, // remove the flat file directly
						mediaDir:  mediaDir,
						size:      sz,
						mod:       st.ModTime(),
						protected: protected[filepath.Clean(entryPath)],
					})
				}
				continue
			}
			profDir := entryPath
			outFile := filepath.Join(profDir, "out.mp4")
			st, err := os.Stat(outFile)
			if err != nil || !st.Mode().IsRegular() {
				continue
			}
			sz := st.Size()
			total += sz
			variants = append(variants, variantInfo{
				file:      outFile,
				profDir:   profDir,
				mediaDir:  mediaDir,
				size:      sz,
				mod:       st.ModTime(),
				protected: protected[filepath.Clean(outFile)],
			})
		}
	}
	if total <= maxBytes {
		return
	}
	sort.Slice(variants, func(i, j int) bool { return variants[i].mod.Before(variants[j].mod) })
	for _, v := range variants {
		if total <= maxBytes {
			break
		}
		if v.protected {
			continue
		}
		if err := os.RemoveAll(v.profDir); err == nil { // #nosec G304 -- child of configured cacheDir
			total -= v.size
			// Prune empty mediaDir if all its profiles were evicted.
			if rem, rerr := os.ReadDir(v.mediaDir); rerr == nil && len(rem) == 0 {
				_ = os.Remove(v.mediaDir)
			}
		}
	}
}

// PurgeMediaCache removes cached MP4 variants, HLS sessions, and thumbnails for a deleted or modified media item.
func (m *Manager) PurgeMediaCache(mediaID int64) {
	for prof := range Profiles {
		m.hls.Stop(mediaID, prof)
	}
	_ = os.RemoveAll(filepath.Join(m.cacheDir, strconv.FormatInt(mediaID, 10)))
	if m.thumbs != nil {
		m.thumbs.PurgeMedia(mediaID)
	}
}

func regularFileExists(p string) bool {
	st, err := os.Stat(p) // #nosec G304
	return err == nil && st.Mode().IsRegular()
}

type limitedBuffer struct {
	mu    sync.Mutex
	buf   []byte
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.limit {
		b.buf = b.buf[len(b.buf)-b.limit:]
	}
	return len(p), nil
}
func (b *limitedBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return string(b.buf) }
