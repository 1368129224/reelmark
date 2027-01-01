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
	"syscall"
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
	MediaID       int64  `json:"media_id"`
	Src           string `json:"src"`
	Dst           string `json:"dst"`
	Name          string `json:"name"`
	Conflict      string `json:"conflict"`
	ResolvedDst   string `json:"resolved_dst"`
	Size          int64  `json:"size"`
	AbsDst        string `json:"-"`
	BaseCandidate string `json:"-"`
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
	undoMu     sync.Mutex
	wg         sync.WaitGroup
}

func New(db *store.Store, configPath string, cfgFn func() *config.Config, emit func(string, any)) *Engine {
	return &Engine{
		db: db, configPath: configPath, cfgFn: cfgFn, emit: emit,
		jobs: make(chan int64, 128), jobMap: map[int64]queuedJob{},
	}
}

func (e *Engine) Wait() {
	e.wg.Wait()
}

func (e *Engine) targetRoot(t config.Target) string {
	return config.ResolvePath(e.configPath, t.Path)
}

func (e *Engine) sourceRoot(sourceID string) (string, error) {
	cfg := e.cfgFn()
	src, ok := cfg.Source(sourceID)
	if !ok || !src.Enabled {
		return "", fmt.Errorf("来源目录 %q 不存在或未启用", sourceID)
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
		return p, t, "", errors.New("整理目标不存在，请在设置中添加整理目标")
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
	if *p.MinStars < 0 || *p.MinStars > 5 {
		return p, t, "", errors.New("min_stars 必须在 0-5")
	}
	if p.OnlyWatched == nil {
		p.OnlyWatched = boolPtr(cfg.Organize.RequireWatched)
	}
	if _, err := naming.SanitizeSubdir(p.Subdir); err != nil {
		return p, t, "", fmt.Errorf("附加子目录不合法: %w", err)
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
	if stars == 0 && m.OrgStars >= 1 && m.OrgStars <= 5 {
		stars = m.OrgStars
	}
	if len(p.IDs) == 1 && p.Stars >= 1 && p.Stars <= 5 {
		stars = p.Stars
	}
	if stars < 0 || stars > 5 {
		stars = 0
	}
	data := naming.TemplateData(stars, m.RelPath, m.Duration, m.Width, m.Height, index, m.SourceID, now)
	if strings.TrimSpace(m.OrgTag) != "" {
		data["Tag"] = naming.Sanitize(m.OrgTag)
		data["RawTag"] = m.OrgTag
	}
	if m.CustomTitle {
		if strings.TrimSpace(m.Title) != "" {
			data["Name"] = naming.Sanitize(m.Title)
			data["RawName"] = m.Title
		}
	} else if strings.TrimSpace(m.Title) != "" && m.Title != "未命名" {
		data["Name"] = naming.Sanitize(m.Title)
		data["RawName"] = m.Title
	}
	if len(p.IDs) == 1 {
		if p.Tag != "" {
			data["Tag"] = naming.Sanitize(p.Tag)
			data["RawTag"] = p.Tag
		}
		if p.Name != "" {
			data["Name"] = naming.Sanitize(p.Name)
			data["RawName"] = p.Name
		}
	}
	if p.Suffix || m.RandomSuffix {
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
	baseRel, rerr := filepath.Rel(root, candidate)
	if rerr != nil {
		baseRel = rel
	}
	return PlanItem{
		MediaID:       m.ID,
		Src:           m.RelPath,
		Dst:           filepath.ToSlash(baseRel),
		Name:          filepath.Base(resolved),
		Conflict:      conflict,
		ResolvedDst:   filepath.ToSlash(rel),
		Size:          m.Size,
		AbsDst:        resolved,
		BaseCandidate: candidate,
	}, "", nil
}

func chooseDestination(candidate, policy string, reserved map[string]bool) (bool, string, string, error) {
	inBatch := reserved[candidate]
	_, statErr := os.Lstat(candidate) // #nosec G304 -- candidate built from SafeJoin + Sanitize
	onDisk := statErr == nil

	if !inBatch && !onDisk {
		return false, "none", candidate, nil
	}
	// Never allow two items in the same batch to overwrite each other and destroy the first item!
	effectivePolicy := policy
	if inBatch && policy == "overwrite" {
		effectivePolicy = "rename"
	}
	exists := func(p string) bool {
		if reserved[p] {
			return true
		}
		_, err := os.Lstat(p) // #nosec G304
		return err == nil
	}
	switch effectivePolicy {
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
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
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
	id, err := e.db.CreateBatch(context.Background(), store.OrganizeBatch{
		TargetID: p.TargetID, Mode: p.Mode, RuleJSON: string(rule), Total: plan.Count,
	})
	if err != nil {
		return 0, err
	}
	e.putJob(queuedJob{
		batchID: id, mode: p.Mode, policy: p.OnConflict, params: p,
		targetRoot: plan.TargetRoot, items: plan.Items,
	})
	select {
	case e.jobs <- id:
	default:
		_, _ = e.takeJob(id)
		_ = e.db.UpdateBatch(context.Background(), id, "failed", 0, plan.Count)
		return 0, errors.New("整理队列繁忙，请稍后重试")
	}
	return id, nil
}

func (e *Engine) runBatch(ctx context.Context, id int64) {
	j, ok := e.takeJob(id)
	if !ok {
		return
	}
	okCount, failCount := 0, 0
	usedInBatch := map[string]bool{}
	if e.emit != nil {
		e.emit("organize", map[string]any{"batch_id": id, "status": "running", "total": len(j.items)})
	}
	interrupted := false
	for i, pi := range j.items {
		if ctx.Err() != nil {
			interrupted = true
			break
		}
		m, err := e.db.GetMedia(ctx, pi.MediaID)
		var srcRoot, srcAbs, dst string
		var size int64
		if err == nil {
			if m.Status == "organized" || m.Status == "deleted" {
				err = errors.New("媒体项已被整理或删除")
			}
		}
		if err == nil {
			srcRoot, err = e.sourceRoot(m.SourceID)
		}
		if err == nil {
			srcAbs, err = naming.SafeJoin(srcRoot, m.RelPath)
		}
		if err == nil {
			dst = pi.AbsDst
			// Use previewed AbsDst directly if still free (preserves exact random suffix & avoids "(1) (1)").
			_, statErr := os.Lstat(dst)
			dstOccupied := usedInBatch[dst] || (statErr == nil && (j.policy != "overwrite" || usedInBatch[dst]))
			if dstOccupied {
				base := pi.BaseCandidate
				if base == "" {
					base = pi.AbsDst
				}
				_, conflict, resolved, cerr := chooseDestination(base, j.policy, usedInBatch)
				if cerr != nil {
					err = cerr
				} else if conflict == "skip" {
					err = errors.New("目标已存在（跳过）")
				} else {
					dst = resolved
				}
			}
		}
		if err == nil {
			err = os.MkdirAll(filepath.Dir(dst), 0o700)
		}
		if err == nil {
			size = m.Size
			// Use background context for the single in-flight file operation so SIGTERM doesn't leave a half-moved file.
			allowOverwrite := j.policy == "overwrite" && !usedInBatch[dst]
			if j.mode == "copy" {
				err = copyFileSafe(srcAbs, dst, allowOverwrite)
			} else {
				err = moveFileSafe(srcAbs, dst, allowOverwrite)
			}
		}
		item := store.OrganizeItem{
			BatchID: id, MediaID: pi.MediaID, SrcPath: srcAbs, DstPath: dst,
			SrcRoot: srcRoot, TargetRoot: j.targetRoot, Size: size,
		}
		if err != nil {
			item.Error = err.Error()
			failCount++
		} else {
			usedInBatch[dst] = true
			if ierr := e.db.AddBatchItem(context.Background(), item); ierr != nil {
				failCount++
			} else {
				toRel, rerr := filepath.Rel(j.targetRoot, dst)
				if rerr != nil {
					toRel = filepath.Base(dst)
				}
				if merr := e.db.MarkOrganized(context.Background(), m.ID, j.mode+":"+filepath.ToSlash(toRel), j.mode == "copy"); merr != nil {
					failCount++
				} else {
					okCount++
				}
			}
		}
		if item.Error != "" {
			_ = e.db.AddBatchItem(context.Background(), item)
		}
		_ = e.db.UpdateBatch(context.Background(), id, "running", okCount, failCount)
		if e.emit != nil {
			e.emit("organize", map[string]any{
				"batch_id": id, "status": "running", "done": i + 1, "total": len(j.items),
				"ok": okCount, "fail": failCount, "name": filepath.Base(dst),
			})
		}
	}
	status := "done"
	if interrupted {
		status = "failed"
	} else if len(j.items) > 0 && okCount == 0 && failCount > 0 {
		status = "failed"
	}
	_ = e.db.UpdateBatch(context.Background(), id, status, okCount, failCount)
	e.db.Auditf(context.Background(), "organize_batch", "batch=%d mode=%s target=%s ok=%d fail=%d status=%s",
		id, j.mode, j.params.TargetID, okCount, failCount, status)
	if e.emit != nil {
		e.emit("organize", map[string]any{
			"batch_id": id, "status": status, "total": len(j.items), "ok": okCount, "fail": failCount,
		})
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
	if !overwrite {
		if _, lerr := os.Lstat(dst); lerr == nil {
			return fmt.Errorf("目标文件已存在: %s", dst)
		}
	}
	// Always stage via temporary file in destination directory + fsync + atomic rename
	// so crashes never leave truncated files at dst.
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".rm-stage-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := copyContents(tmp, in, st.Size(), st.Mode().Perm()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if !overwrite {
		// Guard against race right before rename.
		if err := os.Link(tmpName, dst); err == nil {
			_ = os.Remove(tmpName)
			return nil
		} else if _, lerr := os.Lstat(dst); lerr == nil {
			return fmt.Errorf("目标文件已存在: %s", dst)
		}
	}
	return os.Rename(tmpName, dst)
}

func copyContents(out *os.File, in io.Reader, size int64, perm os.FileMode) error {
	if perm == 0 {
		perm = 0o600
	}
	// Best-effort chmod: SMB/FAT/FUSE mounts may return EPERM/ENOTSUP on chmod.
	if err := out.Chmod(perm); err != nil && !errors.Is(err, syscall.EPERM) && !errors.Is(err, syscall.EOPNOTSUPP) {
		_ = err
	}
	n, err := io.Copy(out, in)
	if err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("复制不完整: 期望 %d 字节，实际 %d", size, n)
	}
	if err := out.Sync(); err != nil && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.EOPNOTSUPP) {
		return err
	}
	return nil
}

func moveFileSafe(src, dst string, overwrite bool) error {
	inSt, err := os.Lstat(src) // #nosec G304 -- SafeJoin verified by caller
	if err != nil {
		return err
	}
	if !inSt.Mode().IsRegular() {
		return errors.New("只能整理普通文件")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	if filepath.Clean(src) == filepath.Clean(dst) {
		return nil
	}
	if !overwrite {
		// Same-FS zero-copy fast path: try atomic hardlink + unlink first, then Rename if dst absent.
		if err := os.Link(src, dst); err == nil {
			return os.Remove(src)
		}
		if _, lerr := os.Lstat(dst); lerr == nil {
			return fmt.Errorf("目标文件已存在: %s", dst)
		}
		if err := os.Rename(src, dst); err == nil {
			return nil
		}
		return copyThenDelete(src, dst, false)
	}
	// Overwrite=true: try atomic zero-copy os.Rename on same filesystem first!
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	return copyThenDelete(src, dst, true)
}

func copyThenDelete(src, dst string, overwrite bool) error {
	if err := copyFileSafe(src, dst, overwrite); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		return err
	}
	return nil
}

func withinDir(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
