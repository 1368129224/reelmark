// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package organize

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/naming"
	"github.com/1368129224/reelmark/internal/store"
)

type Params struct {
	TargetID       string  `json:"target_id"`
	IDs            []int64 `json:"ids,omitempty"`
	Source         string  `json:"source,omitempty"`
	Dir            string  `json:"dir,omitempty"`
	MinStars       *int    `json:"min_stars,omitempty"`
	OnlyWatched    *bool   `json:"only_watched,omitempty"`
	Mode           string  `json:"mode,omitempty"`
	OnConflict     string  `json:"on_conflict,omitempty"`
	Template       string  `json:"template,omitempty"`
	SubdirTemplate string  `json:"subdir_template,omitempty"`
	Tag            string  `json:"tag,omitempty"`
	Name           string  `json:"name,omitempty"`
	Subdir         string  `json:"subdir,omitempty"`
	Stars          int     `json:"stars,omitempty"`
	Suffix         bool    `json:"suffix,omitempty"`
	Confirm        bool    `json:"confirm,omitempty"`
}

type PlanItem struct {
	MediaID     int64  `json:"media_id"`
	Src         string `json:"src"`
	Dst         string `json:"dst"`
	Name        string `json:"name"`
	Conflict    string `json:"conflict"`
	ResolvedDst string `json:"resolved_dst"`
	Size        int64  `json:"size"`
	AbsDst      string `json:"-"`
}

type SkippedItem struct {
	MediaID int64  `json:"media_id"`
	Path    string `json:"path"`
	Reason  string `json:"reason"`
}

type Plan struct {
	Count      int           `json:"count"`
	TotalSize  int64         `json:"total_size"`
	TargetID   string        `json:"target_id"`
	Mode       string        `json:"mode"`
	TargetRoot string        `json:"target_root"`
	Items      []PlanItem    `json:"items"`
	Skipped    []SkippedItem `json:"skipped"`
}

type Engine struct {
	db         *store.Store
	configPath string
	cfgFn      func() *config.Config
	emit       func(string, any)
	jobs       chan int64
	jobMu      sync.Mutex
	jobMap     map[int64]queuedJob
}

type jobRequest struct {
	BatchID    int64
	TargetID   string
	Mode       string
	TargetRoot string
	Params     Params
	Items      []PlanItem
}

func New(db *store.Store, configPath string, cfgFn func() *config.Config, emit func(string, any)) *Engine {
	return &Engine{db: db, configPath: configPath, cfgFn: cfgFn, emit: emit, jobs: make(chan int64, 64), jobMap: map[int64]queuedJob{}}
}

func (e *Engine) targetRoot(t config.Target) string {
	return config.ResolvePath(e.configPath, t.Path)
}

func (e *Engine) sourceRoot(sourceID string) (string, error) {
	cfg := e.cfgFn()
	src, ok := cfg.Source(sourceID)
	if !ok || !src.Enabled {
		return "", fmt.Errorf("源 %q 不存在或未启用", sourceID)
	}
	return config.ResolvePath(e.configPath, src.Path), nil
}

func boolPtr(b bool) *bool { return &b }
func intPtr(i int) *int    { return &i }

func (e *Engine) normalizeParams(p Params) (Params, config.Target, string, error) {
	cfg := e.cfgFn()
	if p.TargetID == "" {
		p.TargetID = cfg.Organize.DefaultTarget
	}
	t, ok := cfg.Target(p.TargetID)
	if !ok {
		return p, t, "", errors.New("整理目标不存在，请在设置中添加目标目录")
	}
	if p.Mode == "" {
		p.Mode = t.Mode
	}
	if p.Mode != "move" && p.Mode != "copy" {
		return p, t, "", errors.New("mode 必须是 move 或 copy")
	}
	if p.OnConflict == "" {
		p.OnConflict = t.OnConflict
	}
	switch p.OnConflict {
	case "rename", "suffix", "skip", "overwrite":
	default:
		return p, t, "", errors.New("无效的冲突策略")
	}
	if p.Template == "" {
		p.Template = t.Template
	}
	if p.SubdirTemplate == "" {
		p.SubdirTemplate = t.SubdirTemplate
	}
	if p.MinStars == nil {
		p.MinStars = intPtr(cfg.Organize.MinStars)
	}
	if *p.MinStars < 1 || *p.MinStars > 5 {
		return p, t, "", errors.New("min_stars 必须在 1-5")
	}
	if p.OnlyWatched == nil {
		p.OnlyWatched = boolPtr(cfg.Organize.RequireWatched)
	}
	if _, err := naming.SanitizeSubdir(p.Subdir); err != nil {
		return p, t, "", fmt.Errorf("子目录不合法: %w", err)
	}
	return p, t, e.targetRoot(t), nil
}

func (e *Engine) candidates(p Params) ([]store.Media, error) {
	if len(p.IDs) > 0 {
		seen := map[int64]bool{}
		ids := make([]int64, 0, len(p.IDs))
		for _, id := range p.IDs {
			if id > 0 && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		m, err := e.db.MediaPaths(context.Background(), ids)
		if err != nil {
			return nil, err
		}
		var out []store.Media
		for _, id := range ids {
			if item, ok := m[id]; ok && item.Status != "deleted" {
				out = append(out, item)
			}
		}
		return out, nil
	}
	return e.db.MediaCandidates(context.Background(), p.Source, p.Dir, *p.MinStars, *p.OnlyWatched, false)
}

func (e *Engine) Preview(p Params) (Plan, error) {
	p, _, root, err := e.normalizeParams(p)
	plan := Plan{TargetID: p.TargetID, Items: []PlanItem{}, Skipped: []SkippedItem{}, TargetRoot: root}
	if err != nil {
		return plan, err
	}
	ms, err := e.candidates(p)
	if err != nil {
		return plan, err
	}
	now := time.Now()
	reserved := map[string]bool{}
	for i, m := range ms {
		if m.Organized || m.Status == "organized" {
			plan.Skipped = append(plan.Skipped, SkippedItem{MediaID: m.ID, Path: m.RelPath, Reason: "已整理"})
			continue
		}
		pi, skipReason, err := e.planItem(m, p, root, i+1, now, reserved)
		if err != nil {
			plan.Skipped = append(plan.Skipped, SkippedItem{MediaID: m.ID, Path: m.RelPath, Reason: err.Error()})
			continue
		}
		if skipReason != "" {
			plan.Skipped = append(plan.Skipped, SkippedItem{MediaID: m.ID, Path: m.RelPath, Reason: skipReason})
			continue
		}
		plan.Items = append(plan.Items, pi)
		plan.TotalSize += m.Size
	}
	plan.Count = len(plan.Items)
	plan.Mode = p.Mode
	return plan, nil
}

func (e *Engine) planItem(m store.Media, p Params, root string, index int, now time.Time, reserved map[string]bool) (PlanItem, string, error) {
	stars := m.Rating
	if p.Stars >= 1 && p.Stars <= 5 && (len(p.IDs) <= 1 || p.Stars > 0) {
		// Explicit single-item star override from the workspace form.
		if len(p.IDs) == 1 {
			stars = p.Stars
		}
	}
	if stars < 1 || stars > 5 {
		stars = 4
	}
	data := naming.TemplateData(stars, m.RelPath, m.Duration, m.Width, m.Height, index, m.SourceID, now)
	// Prefer per-file category/tag and title saved on the server (workspace & PWA inputs).
	if strings.TrimSpace(m.OrgTag) != "" {
		data["Tag"] = naming.Sanitize(m.OrgTag)
		data["RawTag"] = m.OrgTag
	}
	if strings.TrimSpace(m.Title) != "" && m.Title != "未命名" {
		data["Name"] = naming.Sanitize(m.Title)
		data["RawName"] = m.Title
	}
	// Explicit single-item override from the workspace form takes highest precedence.
	if len(p.IDs) == 1 && p.Tag != "" {
		data["Tag"] = naming.Sanitize(p.Tag)
	}
	if len(p.IDs) == 1 && p.Name != "" {
		data["Name"] = naming.Sanitize(p.Name)
	}
	if p.Suffix {
		data["Name"] = fmt.Sprintf("%s-%s", data["Name"], randomToken(6))
	}
	dir, name, err := naming.BuildTarget(root, p.Template, p.SubdirTemplate, data, m.Ext)
	if err != nil {
		return PlanItem{}, "", err
	}
	if sub, err := naming.SanitizeSubdir(p.Subdir); err != nil {
		return PlanItem{}, "", err
	} else if sub != "" {
		dir, err = naming.SafeJoin(dir, sub)
		if err != nil {
			return PlanItem{}, "", err
		}
	}
	candidate := filepath.Join(dir, name)
	_, conflict, resolved, err := chooseDestination(candidate, p.OnConflict, reserved)
	if err != nil {
		return PlanItem{}, "", err
	}
	if conflict == "skip" {
		return PlanItem{}, "目标已存在（策略为跳过）", nil
	}
	reserved[resolved] = true
	rel, err := filepath.Rel(root, resolved)
	if err != nil {
		return PlanItem{}, "", err
	}
	return PlanItem{MediaID: m.ID, Src: m.RelPath, Dst: filepath.ToSlash(rel), Name: filepath.Base(resolved), Conflict: conflict, ResolvedDst: filepath.ToSlash(rel), Size: m.Size, AbsDst: resolved}, "", nil
}

func chooseDestination(candidate, policy string, reserved map[string]bool) (bool, string, string, error) {
	exists := func(p string) bool {
		if reserved[p] {
			return true
		}
		_, err := os.Lstat(p) // #nosec G304 -- candidate built from SafeJoin + Sanitize
		return err == nil
	}
	if !exists(candidate) {
		return false, "none", candidate, nil
	}
	switch policy {
	case "skip":
		return true, "skip", candidate, nil
	case "overwrite":
		return true, "exists", candidate, nil
	case "suffix":
		dir, ext := filepath.Dir(candidate), filepath.Ext(candidate)
		stem := strings.TrimSuffix(filepath.Base(candidate), ext)
		for i := 0; i < 32; i++ {
			c := filepath.Join(dir, stem+"-"+randomToken(6)+ext)
			if !exists(c) {
				return true, "suffix", c, nil
			}
		}
		return false, "", "", errors.New("无法生成不冲突的随机后缀")
	default: // rename
		dir, ext := filepath.Dir(candidate), filepath.Ext(candidate)
		stem := strings.TrimSuffix(filepath.Base(candidate), ext)
		for i := 1; i <= 1000; i++ {
			c := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
			if !exists(c) {
				return true, "rename", c, nil
			}
		}
		return false, "", "", errors.New("同名文件过多")
	}
}

type queuedJob struct {
	batchID    int64
	mode       string
	policy     string
	params     Params
	targetRoot string
	items      []PlanItem
}

func (e *Engine) Start(ctx context.Context) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case id := <-e.jobs:
				e.runBatch(ctx, id)
			}
		}
	}()
}

func (e *Engine) putJob(j queuedJob) {
	e.jobMu.Lock()
	defer e.jobMu.Unlock()
	e.jobMap[j.batchID] = j
}

func (e *Engine) takeJob(id int64) (queuedJob, bool) {
	e.jobMu.Lock()
	defer e.jobMu.Unlock()
	j, ok := e.jobMap[id]
	delete(e.jobMap, id)
	return j, ok
}

func (e *Engine) Enqueue(p Params) (int64, error) {
	p, _, _, err := e.normalizeParams(p)
	if err != nil {
		return 0, err
	}
	plan, err := e.Preview(p)
	if err != nil {
		return 0, err
	}
	rule, _ := json.Marshal(p)
	id, err := e.db.CreateBatch(context.Background(), store.OrganizeBatch{TargetID: p.TargetID, Mode: p.Mode, RuleJSON: string(rule), Total: plan.Count})
	if err != nil {
		return 0, err
	}
	e.putJob(queuedJob{batchID: id, mode: p.Mode, policy: p.OnConflict, params: p, targetRoot: plan.TargetRoot, items: plan.Items})
	e.jobs <- id
	return id, nil
}

func (e *Engine) runBatch(ctx context.Context, id int64) {
	j, ok := e.takeJob(id)
	if !ok {
		return
	}
	okCount, failCount := 0, 0
	if e.emit != nil {
		e.emit("organize", map[string]any{"batch_id": id, "status": "running", "total": len(j.items)})
	}
	for i, pi := range j.items {
		if ctx.Err() != nil {
			break
		}
		m, err := e.db.GetMedia(ctx, pi.MediaID)
		var srcRoot, srcAbs, dst string
		var size int64
		if err == nil {
			srcRoot, err = e.sourceRoot(m.SourceID)
		}
		if err == nil {
			srcAbs, err = naming.SafeJoin(srcRoot, m.RelPath)
		}
		if err == nil {
			dst = pi.AbsDst
			// Re-evaluate collisions at execution time in case files appeared after preview.
			reserved := map[string]bool{}
			_, conflict, resolved, cerr := chooseDestination(dst, j.policy, reserved)
			if cerr != nil {
				err = cerr
			} else if conflict == "skip" {
				err = errors.New("目标已存在（skip）")
			} else {
				dst = resolved
			}
		}
		if err == nil {
			err = os.MkdirAll(filepath.Dir(dst), 0o700)
		}
		if err == nil {
			size = m.Size
			if j.mode == "copy" {
				err = copyFileSafe(srcAbs, dst, j.policy == "overwrite")
			} else {
				err = moveFileSafe(srcAbs, dst, j.policy == "overwrite")
			}
		}
		item := store.OrganizeItem{BatchID: id, MediaID: pi.MediaID, SrcPath: srcAbs, DstPath: dst, SrcRoot: srcRoot, TargetRoot: j.targetRoot, Size: size}
		if err != nil {
			item.Error = err.Error()
			failCount++
		} else {
			okCount++
			toRel, rerr := filepath.Rel(j.targetRoot, dst)
			if rerr != nil {
				toRel = filepath.Base(dst)
			}
			_ = e.db.MarkOrganized(ctx, m.ID, j.mode+":"+filepath.ToSlash(toRel), j.mode == "copy")
		}
		if ierr := e.db.AddBatchItem(ctx, item); ierr != nil && err == nil {
			err = ierr
			okCount--
			failCount++
		}
		_ = e.db.UpdateBatch(ctx, id, "running", okCount, failCount)
		if e.emit != nil {
			e.emit("organize", map[string]any{"batch_id": id, "status": "running", "done": i + 1, "total": len(j.items), "ok": okCount, "fail": failCount, "name": pi.Name})
		}
	}
	status := "done"
	_ = e.db.UpdateBatch(context.Background(), id, status, okCount, failCount)
	if e.emit != nil {
		e.emit("organize", map[string]any{"batch_id": id, "status": "done", "total": len(j.items), "ok": okCount, "fail": failCount})
	}
}

func randomToken(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	out := make([]byte, n)
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		for i := range raw {
			raw[i] = byte(time.Now().UnixNano() >> (i % 8))
		}
	}
	for i := range out {
		out[i] = alphabet[int(raw[i])%len(alphabet)]
	}
	return string(out)
}

func copyFileSafe(src, dst string, overwrite bool) error {
	in, err := os.Open(src) // #nosec G304 -- SafeJoin verified by caller
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	st, err := in.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return errors.New("只能整理普通文件")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	if overwrite {
		tmp, err := os.CreateTemp(filepath.Dir(dst), ".rm-copy-*")
		if err != nil {
			return err
		}
		tmpName := tmp.Name()
		defer func() { _ = os.Remove(tmpName) }()
		if err := copyContents(tmp, in, st.Size()); err != nil {
			return err
		}
		if err := tmp.Close(); err != nil {
			return err
		}
		return os.Rename(tmpName, dst)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304
	if err != nil {
		return err
	}
	if err := copyContents(out, in, st.Size()); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

func copyContents(out *os.File, in io.Reader, size int64) error {
	if err := out.Chmod(0o600); err != nil {
		return err
	}
	n, err := io.Copy(out, in)
	if err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("复制不完整: 期望 %d 字节，实际 %d", size, n)
	}
	return out.Sync()
}

func moveFileSafe(src, dst string, overwrite bool) error {
	if !overwrite {
		// Atomic hard-link + unlink avoids clobbering a concurrently created target on
		// the same filesystem.
		if err := os.Link(src, dst); err == nil {
			return os.Remove(src)
		} else if _, lerr := os.Lstat(dst); lerr == nil {
			return fmt.Errorf("目标文件已存在: %s", dst)
		}
		return copyThenDelete(src, dst)
	}
	// Atomic overwrite via temp file on destination filesystem.
	dir := filepath.Dir(dst)
	tmp, err := os.CreateTemp(dir, ".rm-move-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(tmpName)
	in, err := os.Open(src) // #nosec G304
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(tmpName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304
	if err != nil {
		return err
	}
	st, _ := in.Stat()
	if err := copyContents(out, in, st.Size()); err != nil {
		_ = out.Close()
		_ = os.Remove(tmpName)
		return err
	}
	_ = out.Close()
	if err := os.Rename(tmpName, dst); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Remove(src)
}

func copyThenDelete(src, dst string) error {
	if err := copyFileSafe(src, dst, false); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}

func withinDir(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
