// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package scan

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/store"
)

var VideoExt = map[string]bool{
	".mp4": true, ".m4v": true, ".webm": true, ".mov": true, ".mkv": true, ".ts": true,
	".avi": true, ".flv": true, ".wmv": true, ".mpg": true, ".mpeg": true,
}
var AudioExt = map[string]bool{
	".mp3": true, ".m4a": true, ".aac": true, ".ogg": true, ".oga": true,
	".opus": true, ".flac": true, ".wav": true,
}

type Status struct {
	Running    bool      `json:"running"`
	Source     string    `json:"source"`
	Seen       int       `json:"seen"`
	Phase      string    `json:"phase"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	Error      string    `json:"error,omitempty"`
}

type Manager struct {
	mu     sync.Mutex
	st     Status
	db     *store.Store
	genSeq atomic.Int64
	emit   func(string, any)
}

func NewManager(db *store.Store, emit func(string, any)) *Manager {
	m := &Manager{db: db, emit: emit}
	m.genSeq.Store(time.Now().UnixNano())
	return m
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.st
}

func (m *Manager) setStatus(fn func(*Status)) {
	m.mu.Lock()
	fn(&m.st)
	s := m.st
	m.mu.Unlock()
	if m.emit != nil {
		m.emit("scan", s)
	}
}

func (m *Manager) Trigger(sources []config.Source, baseDir string, onlySource string, opts config.ScanConfig, followSymlinks bool) (int64, error) {
	var selected []config.Source
	for _, s := range sources {
		if s.Enabled && (onlySource == "" || s.ID == onlySource) {
			selected = append(selected, s)
		}
	}
	if onlySource != "" && len(selected) == 0 {
		return 0, errors.New("源不存在或未启用")
	}
	m.mu.Lock()
	if m.st.Running {
		m.mu.Unlock()
		return 0, errors.New("扫描正在进行中")
	}
	m.st = Status{Running: true, Source: onlySource, Phase: "starting", StartedAt: time.Now()}
	sid := m.st.StartedAt.UnixNano()
	m.mu.Unlock()
	allCopy := append([]config.Source(nil), sources...)
	go m.run(allCopy, selected, baseDir, opts, followSymlinks, sid)
	return sid, nil
}

func (m *Manager) run(allSources, selected []config.Source, baseDir string, opts config.ScanConfig, followSymlinks bool, sid int64) {
	start := time.Now()
	var allErr []string
	_ = m.db.SyncSources(context.Background(), allSources, baseDir)
	for _, src := range selected {
		root := config.ResolvePath(filepath.Join(baseDir, "config.toml"), src.Path)
		err := m.scanSource(context.Background(), src.ID, root, src.Exclude, opts.ExtraExt, followSymlinks, sid)
		if err != nil {
			allErr = append(allErr, src.ID+": "+err.Error())
		}
	}
	m.setStatus(func(st *Status) {
		st.Running = false
		st.Phase = "done"
		st.FinishedAt = time.Now()
		st.Source = ""
		if len(allErr) > 0 {
			st.Error = strings.Join(allErr, "; ")
			st.Phase = "done_with_errors"
		}
	})
	_ = start
}

func (m *Manager) scanSource(ctx context.Context, sourceID, root string, exclude, extraExt []string, followSymlinks bool, gen int64) error {
	allowed := map[string]bool{}
	for k := range VideoExt {
		allowed[k] = true
	}
	for k := range AudioExt {
		allowed[k] = true
	}
	for _, e := range extraExt {
		e = strings.ToLower(e)
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		allowed[e] = true
	}
	var batch []store.ScanItem
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		_, err := m.db.ApplyScanBatch(ctx, sourceID, batch, gen)
		batch = batch[:0]
		return err
	}
	m.setStatus(func(st *Status) { st.Source = sourceID; st.Phase = "walking" })
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil || rel == "." {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if excluded(relSlash, exclude) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() && !followSymlinks {
				return filepath.SkipDir
			}
			info, err := d.Info()
			if err != nil || !info.Mode().IsRegular() {
				return nil
			}
		} else if d.IsDir() {
			return nil
		} else if !d.Type().IsRegular() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(rel))
		if !allowed[ext] {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		var ino int64
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			ino = int64(st.Ino)
		}
		batch = append(batch, store.ScanItem{RelPath: relSlash, Size: info.Size(), MtimeNS: info.ModTime().UnixNano(), Inode: ino, Ext: ext, ScanGen: gen})
		m.setStatus(func(st *Status) { st.Seen++ })
		if len(batch) >= 500 {
			return flush()
		}
		return nil
	})
	if err != nil {
		_ = flush()
		return err
	}
	if err := flush(); err != nil {
		return err
	}
	_, err = m.db.MarkMissingAfterScan(ctx, sourceID, gen)
	return err
}

func excluded(rel string, patterns []string) bool {
	for _, pat := range patterns {
		pat = strings.TrimSpace(pat)
		if pat == "" {
			continue
		}
		if ok, _ := filepath.Match(pat, rel); ok {
			return true
		}
		for _, seg := range strings.Split(rel, "/") {
			if ok, _ := filepath.Match(pat, seg); ok {
				return true
			}
		}
	}
	return false
}
