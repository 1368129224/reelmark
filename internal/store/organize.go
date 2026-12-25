// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type OrganizeBatch struct {
	ID        int64  `json:"id"`
	CreatedAt int64  `json:"created_at"`
	TargetID  string `json:"target_id"`
	Mode      string `json:"mode"`
	RuleJSON  string `json:"-"`
	OKCount   int    `json:"ok_count"`
	FailCount int    `json:"fail_count"`
	Status    string `json:"status"`
	Total     int    `json:"total,omitempty"`
}

type OrganizeItem struct {
	BatchID    int64  `json:"-"`
	MediaID    int64  `json:"media_id"`
	SrcPath    string `json:"src_path"`
	DstPath    string `json:"dst_path"`
	SrcRoot    string `json:"src_root,omitempty"`
	TargetRoot string `json:"target_root,omitempty"`
	Size       int64  `json:"size"`
	Error      string `json:"error"`
	UndoneAt   int64  `json:"undone_at"`
}

func (s *Store) EnsureOrganizeColumns(ctx context.Context) {
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE organize_item ADD COLUMN src_root TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE organize_item ADD COLUMN target_root TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE organize_batch ADD COLUMN total INTEGER NOT NULL DEFAULT 0`)
}

func (s *Store) CreateBatch(ctx context.Context, b OrganizeBatch) (int64, error) {
	r, err := s.db.ExecContext(ctx, `INSERT INTO organize_batch(created_at,target_id,mode,rule_json,status,total) VALUES(?,?,?,?,'running',?)`,
		time.Now().Unix(), b.TargetID, b.Mode, b.RuleJSON, b.Total)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) UpdateBatch(ctx context.Context, id int64, status string, okCount, failCount int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE organize_batch SET status=?, ok_count=?, fail_count=? WHERE id=?`, status, okCount, failCount, id)
	return err
}

func (s *Store) AddBatchItem(ctx context.Context, item OrganizeItem) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO organize_item(batch_id,media_id,src_path,dst_path,src_root,target_root,size,error) VALUES(?,?,?,?,?,?,?,?)`,
		item.BatchID, item.MediaID, item.SrcPath, item.DstPath, item.SrcRoot, item.TargetRoot, item.Size, item.Error)
	return err
}

func (s *Store) ListBatches(ctx context.Context, page, size int) ([]OrganizeBatch, int, error) {
	if page < 1 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 30
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM organize_batch`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,created_at,target_id,mode,rule_json,ok_count,fail_count,status,total FROM organize_batch ORDER BY id DESC LIMIT ? OFFSET ?`, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	out := []OrganizeBatch{}
	for rows.Next() {
		var b OrganizeBatch
		if err := rows.Scan(&b.ID, &b.CreatedAt, &b.TargetID, &b.Mode, &b.RuleJSON, &b.OKCount, &b.FailCount, &b.Status, &b.Total); err != nil {
			return nil, 0, err
		}
		out = append(out, b)
	}
	return out, total, rows.Err()
}

func (s *Store) GetBatch(ctx context.Context, id int64) (OrganizeBatch, []OrganizeItem, error) {
	var b OrganizeBatch
	err := s.db.QueryRowContext(ctx, `SELECT id,created_at,target_id,mode,rule_json,ok_count,fail_count,status,total FROM organize_batch WHERE id=?`, id).
		Scan(&b.ID, &b.CreatedAt, &b.TargetID, &b.Mode, &b.RuleJSON, &b.OKCount, &b.FailCount, &b.Status, &b.Total)
	if errors.Is(err, sql.ErrNoRows) {
		return b, nil, ErrNotFound
	}
	if err != nil {
		return b, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT batch_id,media_id,src_path,dst_path,src_root,target_root,size,error,undone_at FROM organize_item WHERE batch_id=? ORDER BY rowid`, id)
	if err != nil {
		return b, nil, err
	}
	defer func() { _ = rows.Close() }()
	var items []OrganizeItem
	for rows.Next() {
		var it OrganizeItem
		if err := rows.Scan(&it.BatchID, &it.MediaID, &it.SrcPath, &it.DstPath, &it.SrcRoot, &it.TargetRoot, &it.Size, &it.Error, &it.UndoneAt); err != nil {
			return b, nil, err
		}
		items = append(items, it)
	}
	return b, items, rows.Err()
}

func (s *Store) MarkItemUndone(ctx context.Context, batchID int64, idx int) error {
	// Match by rowid order through a subquery for this batch index.
	_, err := s.db.ExecContext(ctx, `UPDATE organize_item SET undone_at=? WHERE rowid = (SELECT rowid FROM organize_item WHERE batch_id=? ORDER BY rowid LIMIT 1 OFFSET ?)`,
		time.Now().Unix(), batchID, idx)
	return err
}

func (s *Store) RestoreAfterUndo(ctx context.Context, mediaID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media SET status='present', organized=0, organized_to='', organized_at=0 WHERE id=?`, mediaID)
	return err
}

func (s *Store) MarkOrganized(ctx context.Context, mediaID int64, to string, copyMode bool) error {
	status := "organized"
	if copyMode {
		status = "present"
	}
	_, err := s.db.ExecContext(ctx, `UPDATE media SET status=?, organized=1, organized_to=?, organized_at=? WHERE id=?`,
		status, to, time.Now().Unix(), mediaID)
	return err
}
