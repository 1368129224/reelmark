// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Transcode struct {
	ID         int64   `json:"id"`
	MediaID    int64   `json:"media_id"`
	Profile    string  `json:"profile"`
	Status     string  `json:"status"`
	Progress   float64 `json:"progress"`
	OutPath    string  `json:"-"`
	Error      string  `json:"error,omitempty"`
	StartedAt  int64   `json:"started_at,omitempty"`
	FinishedAt int64   `json:"finished_at,omitempty"`
}

func (s *Store) GetTranscode(ctx context.Context, mediaID int64, profile string) (Transcode, error) {
	var t Transcode
	var started, finished sql.NullInt64
	err := s.rdb.QueryRowContext(ctx, `SELECT id,media_id,profile,status,progress,out_path,error,started_at,finished_at FROM transcode WHERE media_id=? AND profile=?`, mediaID, profile).
		Scan(&t.ID, &t.MediaID, &t.Profile, &t.Status, &t.Progress, &t.OutPath, &t.Error, &started, &finished)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	if started.Valid {
		t.StartedAt = started.Int64
	}
	if finished.Valid {
		t.FinishedAt = finished.Int64
	}
	return t, err
}

func (s *Store) UpsertTranscodeQueued(ctx context.Context, mediaID int64, profile, outPath string) (Transcode, error) {
	now := time.Now().Unix()
	var t Transcode
	var started, finished sql.NullInt64
	_, err := s.db.ExecContext(ctx, `INSERT INTO transcode(media_id,profile,status,progress,out_path,error,started_at,finished_at)
		VALUES(?,?, 'queued', 0, ?, '', ?, NULL)
		ON CONFLICT(media_id,profile) DO UPDATE SET status='queued',progress=0,out_path=excluded.out_path,error='',started_at=excluded.started_at,finished_at=NULL`,
		mediaID, profile, outPath, now)
	if err != nil {
		return Transcode{}, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT id,media_id,profile,status,progress,out_path,error,started_at,finished_at FROM transcode WHERE media_id=? AND profile=?`, mediaID, profile).
		Scan(&t.ID, &t.MediaID, &t.Profile, &t.Status, &t.Progress, &t.OutPath, &t.Error, &started, &finished)
	if started.Valid {
		t.StartedAt = started.Int64
	}
	if finished.Valid {
		t.FinishedAt = finished.Int64
	}
	return t, err
}

func (s *Store) UpdateTranscode(ctx context.Context, id int64, status string, progress float64, errMsg string, finished bool) error {
	q := `UPDATE transcode SET status=?, progress=?, error=? WHERE id=?`
	if finished {
		q = `UPDATE transcode SET status=?, progress=?, error=?, finished_at=? WHERE id=?`
		return mustExec(s.db.ExecContext(ctx, q, status, progress, errMsg, time.Now().Unix(), id))
	}
	return mustExec(s.db.ExecContext(ctx, q, status, progress, errMsg, id))
}

func (s *Store) DeleteTranscodeByMedia(ctx context.Context, mediaID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM transcode WHERE media_id=?`, mediaID)
	return err
}

func mustExec(_ sql.Result, err error) error { return err }

func (s *Store) MarkInterruptedTranscodes(ctx context.Context) {
	_, _ = s.db.ExecContext(ctx, `UPDATE transcode SET status='failed', error='服务重启，任务中断' WHERE status IN ('queued','running')`)
}
