// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package organize

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

type UndoFailure struct {
	Dst   string `json:"dst"`
	Error string `json:"error"`
}

func (e *Engine) Undo(ctx context.Context, batchID int64) (int, []UndoFailure, error) {
	b, items, err := e.db.GetBatch(ctx, batchID)
	if err != nil {
		return 0, nil, err
	}
	if b.Status == "running" {
		return 0, nil, errors.New("批次仍在执行中，请稍后再撤销")
	}
	restored := 0
	var failed []UndoFailure
	for idx, it := range items {
		if it.UndoneAt != 0 || it.Error != "" {
			continue
		}
		dst, src := filepath.Clean(it.DstPath), filepath.Clean(it.SrcPath)
		if !withinDir(filepath.Clean(it.TargetRoot), dst) || !withinDir(filepath.Clean(it.SrcRoot), src) {
			failed = append(failed, UndoFailure{Dst: dst, Error: "路径不在记录的根目录内"})
			continue
		}
		var opErr error
		if b.Mode == "move" {
			st, statErr := os.Lstat(dst) // #nosec G304 -- confined to recorded target root
			if statErr != nil || !st.Mode().IsRegular() {
				opErr = errors.New("目标文件已不在原整理位置")
			} else {
				back, _, resolved, cerr := chooseDestination(src, "rename", map[string]bool{})
				_ = back
				if cerr != nil {
					opErr = cerr
				} else {
					if err := os.MkdirAll(filepath.Dir(resolved), 0o700); err != nil {
						opErr = err
					} else {
						opErr = moveFileSafe(dst, resolved, false)
					}
				}
			}
		} else {
			if st, statErr := os.Lstat(dst); statErr == nil && st.Mode().IsRegular() {
				opErr = os.Remove(dst)
			}
		}
		if opErr != nil {
			failed = append(failed, UndoFailure{Dst: dst, Error: opErr.Error()})
			continue
		}
		if err := e.db.MarkItemUndone(ctx, batchID, idx); err == nil {
			_ = e.db.RestoreAfterUndo(ctx, it.MediaID)
			restored++
		}
	}
	if len(failed) > 0 {
		_ = e.db.UpdateBatch(ctx, batchID, "undo_partial", b.OKCount, b.FailCount)
	} else {
		_ = e.db.UpdateBatch(ctx, batchID, "undone", b.OKCount, b.FailCount)
	}
	return restored, failed, nil
}
