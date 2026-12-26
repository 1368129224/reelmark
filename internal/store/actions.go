// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (s *Store) SetRating(ctx context.Context, ids []int64, stars int) (int, error) {
	if stars < 0 || stars > 5 || len(ids) == 0 {
		return 0, fmt.Errorf("评分必须在 0-5 之间")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().Unix()
	n := 0
	for _, id := range ids {
		r, err := tx.ExecContext(ctx, `UPDATE media SET rating=?, rated_at=CASE WHEN ?>0 THEN ? ELSE 0 END WHERE id=? AND status!='deleted'`, stars, stars, now, id)
		if err != nil {
			return n, err
		}
		c, _ := r.RowsAffected()
		n += int(c)
	}
	return n, tx.Commit()
}

// SetOrgTag sets org_tag for multiple items without touching their title.
func (s *Store) SetOrgTag(ctx context.Context, ids []int64, tag string) (int, error) {
	tag = strings.TrimSpace(tag)
	if len(ids) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	n := 0
	for _, id := range ids {
		r, err := tx.ExecContext(ctx, `UPDATE media SET org_tag=? WHERE id=? AND status!='deleted'`, tag, id)
		if err != nil {
			return n, err
		}
		c, _ := r.RowsAffected()
		n += int(c)
	}
	return n, tx.Commit()
}

// SetOrgTitles sets each item's title from titles[i] without touching its org_tag.
func (s *Store) SetOrgTitles(ctx context.Context, ids []int64, titles []string) (int, error) {
	if len(ids) != len(titles) {
		return 0, fmt.Errorf("ids 与 titles 长度不一致")
	}
	if len(ids) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	n := 0
	for i, id := range ids {
		r, err := tx.ExecContext(ctx, `UPDATE media SET title=? WHERE id=? AND status!='deleted'`, strings.TrimSpace(titles[i]), id)
		if err != nil {
			return n, err
		}
		c, _ := r.RowsAffected()
		n += int(c)
	}
	return n, tx.Commit()
}

func (s *Store) SetWatched(ctx context.Context, ids []int64, watched bool, resetProgress bool) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().Unix()
	n := 0
	for _, id := range ids {
		w := 0
		wat := 0
		if watched {
			w, wat = 1, int(now)
		}
		q := `UPDATE media SET watched=?, watched_at=?`
		args := []any{w, wat}
		if !watched && resetProgress {
			q += `, position=0`
		}
		q += ` WHERE id=? AND status!='deleted'`
		args = append(args, id)
		r, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return n, err
		}
		c, _ := r.RowsAffected()
		n += int(c)
	}
	return n, tx.Commit()
}

func (s *Store) UpdateProgressWithDuration(ctx context.Context, id int64, position, duration float64, savePosition bool, threshold float64, markNow bool) (Media, error) {
	cur, err := s.GetMedia(ctx, id)
	if err != nil {
		return cur, err
	}
	if position < 0 {
		position = 0
	}
	if duration <= 0 {
		duration = cur.Duration
	} else if cur.Duration != duration {
		_, _ = s.db.ExecContext(ctx, `UPDATE media SET duration=? WHERE id=?`, duration, id)
	}
	if threshold >= 0 {
		watched := cur.Watched
		wat := cur.WatchedAt
		if markNow || (threshold == 0 && position > 0) || (threshold > 0 && duration > 0 && position/duration >= threshold) {
			watched = true
			wat = time.Now().Unix()
		}
		pos := cur.Position
		if savePosition {
			pos = position
		}
		_, err = s.db.ExecContext(ctx, `UPDATE media SET position=?, duration=?, watched=?, watched_at=? WHERE id=?`, pos, duration, boolInt(watched), wat, id)
		if err != nil {
			return cur, err
		}
		cur.Position, cur.Watched, cur.WatchedAt = pos, watched, wat
	}
	cur.Duration = duration
	return cur, nil
}

func (s *Store) UpdateMediaMeta(ctx context.Context, id int64, duration float64, width, height int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media SET duration=?, width=?, height=? WHERE id=?`, duration, width, height, id)
	return err
}

func (s *Store) MarkDeleted(ctx context.Context, id int64, to string, status string) error {
	now := time.Now().Unix()
	_, err := s.db.ExecContext(ctx, `UPDATE media SET status=?, organized_to=?, organized_at=?, deleted_at=?, organized=CASE WHEN ?='organized' THEN 1 ELSE organized END WHERE id=?`,
		status, to, now, now, status, id)
	return err
}

func (s *Store) MediaCandidates(ctx context.Context, sourceID, dir string, minStars int, onlyWatched bool, includeOrganized bool) ([]Media, error) {
	where := []string{"status='present'"}
	var args []any
	if sourceID != "" {
		where = append(where, "source_id=?")
		args = append(args, sourceID)
	}
	if dir != "" {
		dir = strings.Trim(dir, "/")
		where = append(where, `(parent_dir=? OR rel_path LIKE ? ESCAPE '\')`)
		args = append(args, dir, escapeLike(dir+"/")+"%")
	}
	if minStars > 0 {
		where = append(where, "rating>=?")
		args = append(args, minStars)
	}
	if onlyWatched {
		where = append(where, "watched=1")
	}
	if !includeOrganized {
		where = append(where, "organized=0 AND status!='organized'")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+mediaCols+` FROM media WHERE `+strings.Join(where, " AND ")+` ORDER BY source_id, rel_path`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Media
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetOrgMeta persists per-file organise fields (category/tag, name, stars/suffix flag).
// Empty tag/name or zero stars clear the stored value so it falls back to defaults.
func (s *Store) SetOrgMeta(ctx context.Context, id int64, tag, title string, stars int, suffix bool) (Media, error) {
	cur, err := s.GetMedia(ctx, id)
	if err != nil {
		return cur, err
	}
	if stars < 0 || stars > 5 {
		stars = 0
	}
	tag = strings.TrimSpace(tag)
	title = strings.TrimSpace(title)
	cur.Title = title
	cur.OrgTag, cur.OrgStars = tag, stars
	_, err = s.db.ExecContext(ctx, `UPDATE media SET org_tag=?, org_stars=?, title=? WHERE id=?`, tag, stars, cur.Title, id)
	return cur, err
}
