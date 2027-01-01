// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package store

import (
	"context"
	"fmt"
	"math"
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
		r, err := tx.ExecContext(ctx, `UPDATE media SET rating=?, org_stars=?, rated_at=CASE WHEN ?>0 THEN ? ELSE 0 END WHERE id=? AND status!='deleted'`, stars, stars, stars, now, id)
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
		wat := int64(0)
		if watched {
			w, wat = 1, now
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

func cleanFiniteFloat(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return v
}

func (s *Store) UpdateProgressWithDuration(ctx context.Context, id int64, position, duration float64, savePosition bool, threshold float64, markNow bool) (Media, error) {
	cur, err := s.GetMedia(ctx, id)
	if err != nil {
		return cur, err
	}
	position = cleanFiniteFloat(position)
	duration = cleanFiniteFloat(duration)
	if duration <= 0 {
		duration = cur.Duration
	}
	if duration > 0 && position > duration {
		position = duration
	}
	if threshold >= 0 {
		watched := cur.Watched
		wat := cur.WatchedAt
		playCount := cur.PlayCount
		reached := markNow || (threshold == 0 && position > 0) || (threshold > 0 && duration > 0 && position/duration >= threshold)
		if reached {
			if !watched || wat == 0 {
				wat = time.Now().Unix()
			}
			if !watched || markNow {
				if !watched {
					playCount++
				} else if markNow && duration > 0 && position/duration >= 0.98 {
					playCount++
				}
			}
			watched = true
		}
		pos := cur.Position
		if savePosition {
			// Inspired by Stash: once playback reaches >= 98% or explicitly ends, reset resume position to 0
			// so re-opening starts from the beginning rather than the final frame.
			if duration > 0 && position/duration >= 0.98 && markNow {
				pos = 0
			} else {
				pos = position
			}
		}
		_, err = s.db.ExecContext(ctx, `UPDATE media SET position=?, duration=?, watched=?, watched_at=?, play_count=? WHERE id=?`,
			pos, duration, boolInt(watched), wat, playCount, id)
		if err != nil {
			return cur, err
		}
		cur.Position, cur.Watched, cur.WatchedAt, cur.PlayCount = pos, watched, wat, playCount
	} else if duration != cur.Duration && duration > 0 {
		_, err = s.db.ExecContext(ctx, `UPDATE media SET duration=? WHERE id=?`, duration, id)
		if err != nil {
			return cur, err
		}
	}
	cur.Duration = duration
	return cur, nil
}

func (s *Store) UpdateMediaMeta(ctx context.Context, id int64, duration float64, width, height int) error {
	duration = cleanFiniteFloat(duration)
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}
	_, err := s.db.ExecContext(ctx, `UPDATE media SET
		duration = CASE WHEN ?>0 THEN ? ELSE duration END,
		width = CASE WHEN ?>0 THEN ? ELSE width END,
		height = CASE WHEN ?>0 THEN ? ELSE height END
		WHERE id=?`, duration, duration, width, width, height, height, id)
	return err
}

func (s *Store) MarkDeleted(ctx context.Context, id int64, to string, status string) error {
	now := time.Now().Unix()
	if status == "organized" {
		_, err := s.db.ExecContext(ctx, `UPDATE media SET status='organized', organized=1, organized_to=?, organized_at=? WHERE id=?`, to, now, id)
		return err
	}
	// Preserve existing organized_to / organized_at audit trail when deleting a file.
	_, err := s.db.ExecContext(ctx, `UPDATE media SET status=?, deleted_at=? WHERE id=?`, status, now, id)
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
	rows, err := s.rdb.QueryContext(ctx, `SELECT `+mediaCols+` FROM media WHERE `+strings.Join(where, " AND ")+` ORDER BY source_id, rel_path`, args...)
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

// SetOrgMeta persists per-file organise fields (category/tag, title, stars, and random_suffix preference).
// Empty tag/name clear the stored value so it falls back to defaults.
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
	_, err = s.db.ExecContext(ctx, `UPDATE media SET org_tag=?, org_stars=?, title=?, random_suffix=? WHERE id=? AND status!='deleted'`,
		tag, stars, title, boolInt(suffix), id)
	if err != nil {
		return cur, err
	}
	return s.GetMedia(ctx, id)
}
