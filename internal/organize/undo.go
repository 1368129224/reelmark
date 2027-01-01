// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package organize

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type UndoFailure struct {
	Dst   string `json:"dst"`
	Error string `json:"error"`
}

func (e *Engine) Undo(ctx context.Context, batchID int64) (int, []UndoFailure, error) {
	e.undoMu.Lock()
	defer e.undoMu.Unlock()

	b, items, err := e.db.GetBatch(ctx, batchID)
	if err != nil {
		return 0, nil, err
	}
	if b.Status == "running" {
		return 0, nil, errors.New("批次仍在执行中，请稍后再撤销")
	}
	if b.Status == "undone" {
		return 0, nil, errors.New("该批次已撤销")
	}

	restored := 0
	var failed []UndoFailure
	reserved := map[string]bool{}
	// Undo in reverse order of execution.
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i]
		if it.UndoneAt != 0 || it.Error != "" {
			continue
		}
		dst, src := filepath.Clean(it.DstPath), filepath.Clean(it.SrcPath)
		targetRoot, srcRoot := filepath.Clean(it.TargetRoot), filepath.Clean(it.SrcRoot)
		if !withinDir(targetRoot, dst) || !withinDir(srcRoot, src) {
			failed = append(failed, UndoFailure{Dst: dst, Error: "路径不在记录的根目录内"})
			continue
		}
		var opErr error
		newRelPath := ""
		if b.Mode == "move" {
			st, statErr := os.Lstat(dst) // #nosec G304 -- confined to recorded target root
			if statErr != nil || !st.Mode().IsRegular() {
				opErr = errors.New("目标文件已不在原整理位置")
			} else if it.Size > 0 && st.Size() != it.Size {
				opErr = fmt.Errorf("目标文件大小已变化（%d -> %d），为防丢失已跳过", it.Size, st.Size())
			} else {
				_, _, resolved, cerr := chooseDestination(src, "rename", reserved)
				if cerr != nil {
					opErr = cerr
				} else {
					if err := os.MkdirAll(filepath.Dir(resolved), 0o700); err != nil {
						opErr = err
					} else {
						opErr = moveFileSafe(dst, resolved, false)
						if opErr == nil {
							reserved[resolved] = true
							pruneEmptyParents(filepath.Dir(dst), targetRoot)
							if resolved != src {
								if rel, rerr := filepath.Rel(srcRoot, resolved); rerr == nil {
									newRelPath = filepath.ToSlash(rel)
								}
							}
						}
					}
				}
			}
		} else {
			st, statErr := os.Lstat(dst) // #nosec G304
			if statErr != nil || !st.Mode().IsRegular() {
				opErr = errors.New("复制的目标文件已不存在")
			} else if it.Size > 0 && st.Size() != it.Size {
				opErr = fmt.Errorf("复制的目标文件已被修改（%d -> %d），为防误删已跳过", it.Size, st.Size())
			} else {
				opErr = os.Remove(dst)
				if opErr == nil {
					pruneEmptyParents(filepath.Dir(dst), targetRoot)
				}
			}
		}
		if opErr != nil {
			failed = append(failed, UndoFailure{Dst: dst, Error: opErr.Error()})
			continue
		}
		var markErr error
		if it.RowID > 0 {
			markErr = e.db.MarkItemUndoneByRowID(ctx, it.RowID)
		} else {
			markErr = e.db.MarkItemUndone(ctx, batchID, i)
		}
		if markErr == nil {
			_ = e.db.RestoreAfterUndo(ctx, it.MediaID, newRelPath)
			restored++
		}
	}
	finalStatus := "undone"
	if len(failed) > 0 {
		finalStatus = "undo_partial"
	}
	_ = e.db.UpdateBatch(ctx, batchID, finalStatus, b.OKCount, b.FailCount)
	e.db.Auditf(ctx, "undo_batch", "batch=%d mode=%s restored=%d failed=%d", batchID, b.Mode, restored, len(failed))
	if e.emit != nil {
		e.emit("organize", map[string]any{
			"batch_id": batchID, "status": finalStatus, "restored": restored, "failed": len(failed),
		})
	}
	return restored, failed, nil
}

// pruneEmptyParents removes empty subdirectories created under root, stopping strictly before root.
func pruneEmptyParents(dir, root string) {
	dir = filepath.Clean(dir)
	root = filepath.Clean(root)
	for dir != root && withinDir(root, dir) {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 0 {
			return
		}
		if os.Remove(dir) != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}
