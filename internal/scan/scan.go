// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package scan

import (
	"context"
	"errors"
	"fmt"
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

type devIno struct {
	dev uint64
	ino uint64
}

type Manager struct {
	mu       sync.Mutex
	st       Status
	lastEmit time.Time
	ctx      context.Context
	db       *store.Store
	genSeq   atomic.Int64
	emit     func(string, any)
}

func NewManager(db *store.Store, emit func(string, any)) *Manager {
	m := &Manager{db: db, emit: emit, ctx: context.Background()}
	m.genSeq.Store(time.Now().UnixNano())
	return m
}

func (m *Manager) SetContext(ctx context.Context) {
	if ctx == nil {
		return
	}
	m.mu.Lock()
	m.ctx = ctx
	m.mu.Unlock()
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.st
}

func (m *Manager) setStatus(fn func(*Status), forceEmit bool) {
	m.mu.Lock()
	fn(&m.st)
	now := time.Now()
	shouldEmit := forceEmit || now.Sub(m.lastEmit) >= 150*time.Millisecond
	if shouldEmit {
		m.lastEmit = now
	}
	s := m.st
	m.mu.Unlock()
	if shouldEmit && m.emit != nil {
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
		return 0, errors.New("来源目录不存在或未启用")
	}
	m.mu.Lock()
	if m.st.Running {
		m.mu.Unlock()
		return 0, errors.New("扫描正在进行中")
	}
	sid := m.genSeq.Add(1)
	m.st = Status{Running: true, Source: onlySource, Phase: "starting", StartedAt: time.Now()}
	m.lastEmit = time.Now()
	parentCtx := m.ctx
	s := m.st
	m.mu.Unlock()
	if m.emit != nil {
		m.emit("scan", s)
	}
	allCopy := append([]config.Source(nil), sources...)
	go m.run(parentCtx, allCopy, selected, baseDir, opts, followSymlinks, sid)
	return sid, nil
}

func (m *Manager) run(ctx context.Context, allSources, selected []config.Source, baseDir string, opts config.ScanConfig, followSymlinks bool, sid int64) {
	var allErr []string
	_ = m.db.SyncSources(ctx, allSources, baseDir)
	for _, src := range selected {
		if ctx.Err() != nil {
			allErr = append(allErr, "扫描已中止")
			break
		}
		root := config.ResolvePath(filepath.Join(baseDir, "config.toml"), src.Path)
		err := m.scanSource(ctx, src.ID, root, src.Exclude, opts.ExtraExt, followSymlinks, sid)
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
	}, true)
}

func fileDevIno(info os.FileInfo) (devIno, int64) {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return devIno{dev: uint64(st.Dev), ino: uint64(st.Ino)}, int64(st.Ino)
	}
	return devIno{}, 0
}

func (m *Manager) scanSource(ctx context.Context, sourceID, root string, exclude, extraExt []string, followSymlinks bool, gen int64) error {
	// Guard against unmounted/unreadable source roots: never mark the library missing if the root itself is inaccessible.
	rootInfo, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("来源目录不可访问 (%s): %w", root, err)
	}
	if !rootInfo.IsDir() {
		return fmt.Errorf("来源路径不是目录: %s", root)
	}
	if f, err := os.Open(root); err != nil {
		return fmt.Errorf("来源目录无法读取 (%s): %w", root, err)
	} else {
		_, rerr := f.Readdirnames(1)
		_ = f.Close()
		if rerr != nil && !errors.Is(rerr, os.ErrNotExist) && rerr.Error() != "EOF" {
			return fmt.Errorf("来源目录读取异常 (%s): %w", root, rerr)
		}
	}

	allowed := map[string]bool{}
	for k := range VideoExt {
		allowed[k] = true
	}
	for k := range AudioExt {
		allowed[k] = true
	}
	for _, e := range extraExt {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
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

	visitedDirs := map[devIno]bool{}
	if id, _ := fileDevIno(rootInfo); id.ino != 0 {
		visitedDirs[id] = true
	}

	m.setStatus(func(st *Status) { st.Source = sourceID; st.Phase = "walking" }, true)

	var walkTree func(physRoot, relPrefix string) error
	walkTree = func(physRoot, relPrefix string) error {
		return filepath.WalkDir(physRoot, func(p string, d fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				return nil
			}
			subRel, err := filepath.Rel(physRoot, p)
			if err != nil || subRel == "." {
				return nil
			}
			rel := subRel
			if relPrefix != "" {
				rel = filepath.Join(relPrefix, subRel)
			}
			relSlash := filepath.ToSlash(rel)

			isSym := d.Type()&os.ModeSymlink != 0
			if excluded(relSlash, exclude) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}

			var info os.FileInfo
			if isSym {
				if !followSymlinks {
					return nil
				}
				targetInfo, serr := os.Stat(p)
				if serr != nil {
					return nil
				}
				if targetInfo.IsDir() {
					id, _ := fileDevIno(targetInfo)
					if id.ino != 0 {
						if visitedDirs[id] {
							return nil // cycle guard
						}
						visitedDirs[id] = true
					}
					realDir, rerr := filepath.EvalSymlinks(p)
					if rerr != nil {
						return nil
					}
					return walkTree(realDir, rel)
				}
				if !targetInfo.Mode().IsRegular() {
					return nil
				}
				info = targetInfo
			} else if d.IsDir() {
				if dirInfo, derr := d.Info(); derr == nil {
					if id, _ := fileDevIno(dirInfo); id.ino != 0 {
						visitedDirs[id] = true
					}
				}
				return nil
			} else if !d.Type().IsRegular() {
				return nil
			}

			ext := strings.ToLower(filepath.Ext(rel))
			if !allowed[ext] {
				return nil
			}
			if info == nil {
				info, err = d.Info()
				if err != nil {
					return nil
				}
			}
			_, ino := fileDevIno(info)
			batch = append(batch, store.ScanItem{
				RelPath: relSlash,
				Size:    info.Size(),
				MtimeNS: info.ModTime().UnixNano(),
				Inode:   ino,
				Ext:     ext,
				ScanGen: gen,
			})
			m.setStatus(func(st *Status) { st.Seen++ }, false)
			if len(batch) >= 500 {
				return flush()
			}
			return nil
		})
	}

	if err := walkTree(root, ""); err != nil {
		_ = flush()
		return err
	}
	if err := flush(); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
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
