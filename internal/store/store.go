// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/1368129224/reelmark/internal/config"
	"github.com/1368129224/reelmark/internal/naming"
)

type Media struct {
	ID          int64   `json:"id"`
	SourceID    string  `json:"source_id"`
	RelPath     string  `json:"rel_path"`
	Name        string  `json:"name"`
	Title       string  `json:"title"`
	OrgTag      string  `json:"org_tag"`
	OrgStars    int     `json:"org_stars"`
	Size        int64   `json:"size"`
	Mtime       int64   `json:"mtime"`
	Ext         string  `json:"ext"`
	Kind        string  `json:"kind"`
	Duration    float64 `json:"duration"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Rating      int     `json:"rating"`
	RatedAt     int64   `json:"rated_at"`
	Watched     bool    `json:"watched"`
	WatchedAt   int64   `json:"watched_at"`
	Position    float64 `json:"position"`
	Status      string  `json:"status"`
	Organized   bool    `json:"organized"`
	OrganizedTo string  `json:"organized_to"`
	OrganizedAt int64   `json:"organized_at,omitempty"`
}

type SourceStat struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Path           string `json:"path"`
	Enabled        bool   `json:"enabled"`
	Total          int    `json:"total"`
	Watched        int    `json:"watched"`
	Rated          int    `json:"rated"`
	WatchedUnrated int    `json:"watched_unrated"`
	Missing        int    `json:"missing"`
}

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	if err := ensureDir(filepath.Dir(path)); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func ensureDir(d string) error {
	return mkdirAll(d)
}

func (s *Store) Close() error { return s.db.Close() }
func (s *Store) DB() *sql.DB  { return s.db }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
PRAGMA journal_mode = WAL;
CREATE TABLE IF NOT EXISTS source (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, path TEXT NOT NULL, enabled INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS media (
  id INTEGER PRIMARY KEY,
  source_id TEXT NOT NULL,
  rel_path TEXT NOT NULL,
  parent_dir TEXT NOT NULL DEFAULT '',
  size INTEGER NOT NULL,
  mtime_ns INTEGER NOT NULL,
  inode INTEGER NOT NULL DEFAULT 0,
  ext TEXT NOT NULL DEFAULT '',
  duration REAL NOT NULL DEFAULT 0,
  width INTEGER NOT NULL DEFAULT 0,
  height INTEGER NOT NULL DEFAULT 0,
  rating INTEGER NOT NULL DEFAULT 0,
  rated_at INTEGER NOT NULL DEFAULT 0,
  watched INTEGER NOT NULL DEFAULT 0,
  watched_at INTEGER NOT NULL DEFAULT 0,
  position REAL NOT NULL DEFAULT 0,
  organized INTEGER NOT NULL DEFAULT 0,
  organized_to TEXT NOT NULL DEFAULT '',
  organized_at INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'present',
  deleted_at INTEGER NOT NULL DEFAULT 0,
  last_scan INTEGER NOT NULL DEFAULT 0,
  org_tag TEXT NOT NULL DEFAULT '',
  org_stars INTEGER NOT NULL DEFAULT 0,
  title TEXT NOT NULL DEFAULT '',
  UNIQUE(source_id, rel_path)
);
CREATE INDEX IF NOT EXISTS idx_media_state ON media(status, watched, rating);
CREATE INDEX IF NOT EXISTS idx_media_scan ON media(source_id, size, mtime_ns);
CREATE INDEX IF NOT EXISTS idx_media_inode ON media(source_id, inode);
CREATE INDEX IF NOT EXISTS idx_media_parent ON media(source_id, parent_dir);
CREATE TABLE IF NOT EXISTS organize_batch (
  id INTEGER PRIMARY KEY, created_at INTEGER NOT NULL, target_id TEXT NOT NULL,
  mode TEXT NOT NULL, rule_json TEXT NOT NULL, ok_count INTEGER NOT NULL DEFAULT 0,
  fail_count INTEGER NOT NULL DEFAULT 0, status TEXT NOT NULL, total INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS organize_item (
  batch_id INTEGER NOT NULL, media_id INTEGER NOT NULL, src_path TEXT NOT NULL,
  dst_path TEXT NOT NULL, src_root TEXT NOT NULL DEFAULT '', target_root TEXT NOT NULL DEFAULT '',
  size INTEGER NOT NULL, error TEXT NOT NULL DEFAULT '', undone_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS transcode (
  id INTEGER PRIMARY KEY, media_id INTEGER NOT NULL, profile TEXT NOT NULL,
  status TEXT NOT NULL, progress REAL NOT NULL DEFAULT 0, out_path TEXT NOT NULL DEFAULT '',
  error TEXT NOT NULL DEFAULT '', started_at INTEGER, finished_at INTEGER,
  UNIQUE(media_id, profile)
);
CREATE TABLE IF NOT EXISTS setting (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS audit_log (id INTEGER PRIMARY KEY, created_at INTEGER NOT NULL, action TEXT NOT NULL, detail TEXT NOT NULL);
`)
	for _, stmt := range []string{
		`ALTER TABLE media ADD COLUMN org_tag TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE media ADD COLUMN org_stars INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE media ADD COLUMN title TEXT NOT NULL DEFAULT ''`,
	} {
		_, _ = s.db.Exec(stmt) // ignore "duplicate column" on subsequent starts
	}
	return err
}

func (s *Store) SyncSources(ctx context.Context, sources []config.Source, baseDir string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, src := range sources {
		p := config.ResolvePath(filepath.Join(baseDir, "config.toml"), src.Path)
		_, err := tx.Exec(`INSERT INTO source(id,name,path,enabled) VALUES(?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET name=excluded.name, path=excluded.path, enabled=excluded.enabled`,
			src.ID, src.Name, p, boolInt(src.Enabled))
		if err != nil {
			return err
		}
	}
	if len(sources) == 0 {
		_, _ = tx.Exec(`DELETE FROM source`)
		_, _ = tx.Exec(`DELETE FROM media`)
	} else {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(sources)), ",")
		args := make([]any, 0, len(sources))
		for _, src := range sources {
			args = append(args, src.ID)
		}
		_, _ = tx.Exec(`DELETE FROM source WHERE id NOT IN (`+ph+`)`, args...)
		_, _ = tx.Exec(`DELETE FROM media WHERE source_id NOT IN (`+ph+`)`, args...)
	}
	return tx.Commit()
}

func (s *Store) SourceStats(ctx context.Context) ([]SourceStat, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT s.id, s.name, s.path, s.enabled,
 COUNT(m.id), COALESCE(SUM(m.watched),0), COALESCE(SUM(CASE WHEN m.rating>0 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN m.watched=1 AND m.rating=0 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN m.status='missing' THEN 1 ELSE 0 END),0)
FROM source s LEFT JOIN media m ON m.source_id=s.id AND m.status NOT IN ('deleted','organized')
GROUP BY s.id ORDER BY s.name, s.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []SourceStat{}
	for rows.Next() {
		var st SourceStat
		var en int
		if err := rows.Scan(&st.ID, &st.Name, &st.Path, &en, &st.Total, &st.Watched, &st.Rated, &st.WatchedUnrated, &st.Missing); err != nil {
			return nil, err
		}
		st.Enabled = en != 0
		out = append(out, st)
	}
	return out, rows.Err()
}

type ScanItem struct {
	RelPath string
	Size    int64
	MtimeNS int64
	Inode   int64
	Ext     string
	ScanGen int64
}

// ApplyScanBatch applies a batch inside one transaction and returns affected counts.
func (s *Store) ApplyScanBatch(ctx context.Context, sourceID string, batch []ScanItem, gen int64) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	n := 0
	for _, it := range batch {
		changed, err := applyScanItem(ctx, tx, sourceID, it, gen)
		if err != nil {
			return n, err
		}
		if changed {
			n++
		}
	}
	return n, tx.Commit()
}

type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func applyScanItem(ctx context.Context, tx *sql.Tx, sourceID string, it ScanItem, gen int64) (bool, error) {
	parent := path.Dir(it.RelPath)
	if parent == "." || parent == "/" {
		parent = ""
	}
	var id, size, mtime int64
	err := tx.QueryRowContext(ctx, `SELECT id,size,mtime_ns FROM media WHERE source_id=? AND rel_path=?`, sourceID, it.RelPath).Scan(&id, &size, &mtime)
	if err == nil {
		status := "present"
		_, err = tx.ExecContext(ctx, `UPDATE media SET size=?,mtime_ns=?,inode=?,parent_dir=?,ext=?,last_scan=?,status='present',deleted_at=0 WHERE id=?`,
			it.Size, it.MtimeNS, it.Inode, parent, it.Ext, gen, id)
		_ = status
		return size != it.Size || mtime != it.MtimeNS, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if it.Inode != 0 {
		var oldID int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM media WHERE source_id=? AND inode=? AND size=? AND status!='deleted' LIMIT 1`, sourceID, it.Inode, it.Size).Scan(&oldID)
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE media SET rel_path=?,parent_dir=?,mtime_ns=?,ext=?,last_scan=?,status='present' WHERE id=?`,
				it.RelPath, parent, it.MtimeNS, it.Ext, gen, oldID)
			return true, err
		} else if !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
	}
	// A previously deleted path that reappears as a new file starts fresh.
	_, err = tx.ExecContext(ctx, `INSERT INTO media(source_id,rel_path,parent_dir,size,mtime_ns,inode,ext,last_scan)
		VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(source_id,rel_path) DO UPDATE SET size=excluded.size,mtime_ns=excluded.mtime_ns,
		inode=excluded.inode,parent_dir=excluded.parent_dir,ext=excluded.ext,last_scan=excluded.last_scan,
		status='present',deleted_at=0,rating=0,watched=0,position=0`,
		sourceID, it.RelPath, parent, it.Size, it.MtimeNS, it.Inode, it.Ext, gen)
	return true, err
}

func (s *Store) MarkMissingAfterScan(ctx context.Context, sourceID string, gen int64) (int64, error) {
	r, err := s.db.ExecContext(ctx, `UPDATE media SET status='missing' WHERE source_id=? AND status='present' AND last_scan<>?`, sourceID, gen)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

func (s *Store) SetSetting(ctx context.Context, k, v string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO setting(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v)
	return err
}

func (s *Store) Audit(ctx context.Context, action, detail string) {
	_, _ = s.db.ExecContext(ctx, `INSERT INTO audit_log(created_at,action,detail) VALUES(?,?,?)`, time.Now().Unix(), action, detail)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func mediaKind(ext string) string {
	switch strings.ToLower(ext) {
	case ".mp4", ".m4v", ".webm", ".mov", ".mkv", ".ts", ".avi", ".flv", ".wmv", ".mpg", ".mpeg":
		return "video"
	case ".mp3", ".m4a", ".aac", ".ogg", ".oga", ".opus", ".flac", ".wav":
		return "audio"
	}
	return ""
}

const mediaCols = `id,source_id,rel_path,size,mtime_ns,ext,duration,width,height,rating,rated_at,watched,watched_at,position,status,organized,organized_to,organized_at,org_tag,org_stars,title`

func scanMedia(rows interface{ Scan(...any) error }) (Media, error) {
	var m Media
	var watched, org int
	err := rows.Scan(&m.ID, &m.SourceID, &m.RelPath, &m.Size, &m.Mtime, &m.Ext, &m.Duration, &m.Width, &m.Height,
		&m.Rating, &m.RatedAt, &watched, &m.WatchedAt, &m.Position, &m.Status, &org, &m.OrganizedTo, &m.OrganizedAt, &m.OrgTag, &m.OrgStars, &m.Title)
	if err != nil {
		return m, err
	}
	m.Watched = watched != 0
	m.Organized = org != 0
	m.Name = path.Base(m.RelPath)
	if m.Title == "" {
		m.Title = naming.DefaultName(m.Name)
	}
	m.Kind = mediaKind(m.Ext)
	if m.Kind == "" {
		m.Kind = "other"
	}
	return m, nil
}

type BrowseParams struct {
	SourceID      string
	Dir           string
	Q             string
	Filter        string
	Sort          string
	Order         string
	Page          int
	PageSize      int
	KeepOrganized bool
}

type BrowseResult struct {
	Dir        string   `json:"dir"`
	Breadcrumb []string `json:"breadcrumb"`
	Dirs       []string `json:"dirs"`
	Items      []Media  `json:"items"`
	Page       int      `json:"page"`
	PageSize   int      `json:"page_size"`
	Total      int      `json:"total"`
}

func (s *Store) Browse(ctx context.Context, p BrowseParams) (*BrowseResult, error) {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize <= 0 || p.PageSize > 500 {
		p.PageSize = 200
	}
	dir := cleanRelDir(p.Dir)
	where := []string{"source_id=?", "status!='deleted'"}
	args := []any{p.SourceID}
	if dir != "" {
		where = append(where, "parent_dir=?")
		args = append(args, dir)
	} else {
		where = append(where, "parent_dir=''")
	}
	if strings.TrimSpace(p.Q) != "" {
		where = []string{"source_id=?", "status!='deleted'"}
		args = []any{p.SourceID}
		like := "%" + escapeLike(p.Q) + "%"
		if dir != "" {
			where = append(where, `rel_path LIKE ? ESCAPE '\'`)
			args = append(args, escapeLike(dir+"/")+"%")
		}
		where = append(where, `rel_path LIKE ? ESCAPE '\'`)
		args = append(args, like)
	}
	// Move-organized files (status='organized') leave the source and are removed from the list.
	// Copy-organized files remain on disk and follow keep_organized_in_list.
	if p.Filter != "organized" {
		where = append(where, "status!='organized'")
	}
	if !p.KeepOrganized {
		where = append(where, "organized=0")
	}
	switch p.Filter {
	case "unwatched":
		where = append(where, "watched=0 AND position=0")
	case "watched":
		where = append(where, "watched=1")
	case "unrated":
		where = append(where, "rating=0")
	case "rated":
		where = append(where, "rating>0")
	case "organized":
		where = append(where, "(organized=1 OR status='organized')")
	case "missing":
		where = append(where, "status='missing'")
	}
	clause := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM media WHERE `+clause, args...).Scan(&total); err != nil {
		return nil, err
	}
	orderCol := map[string]string{"name": "rel_path", "size": "size", "mtime": "mtime_ns", "rating": "rating", "duration": "duration"}[p.Sort]
	if orderCol == "" {
		orderCol = "rel_path"
	}
	dirOrder := "ASC"
	if p.Order == "desc" {
		dirOrder = "DESC"
	}
	query := `SELECT ` + mediaCols + ` FROM media WHERE ` + clause + ` ORDER BY ` + orderCol + ` ` + dirOrder + `, id ASC LIMIT ? OFFSET ?`
	qargs := append(append([]any{}, args...), p.PageSize, (p.Page-1)*p.PageSize)
	rows, err := s.db.QueryContext(ctx, query, qargs...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []Media{}
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	dirs := []string{}
	if strings.TrimSpace(p.Q) == "" {
		prefix := ""
		if dir != "" {
			prefix = dir + "/"
		}
		drows, err := s.db.QueryContext(ctx, `SELECT DISTINCT parent_dir FROM media WHERE source_id=? AND status!='deleted' AND parent_dir LIKE ? ESCAPE '\' ORDER BY parent_dir`, p.SourceID, escapeLike(prefix)+"%")
		if err == nil {
			seen := map[string]bool{}
			for drows.Next() {
				var pd string
				if drows.Scan(&pd) == nil && pd != dir && strings.HasPrefix(pd, prefix) {
					rest := strings.TrimPrefix(pd, prefix)
					if i := strings.IndexByte(rest, '/'); i >= 0 {
						rest = rest[:i]
					}
					full := rest
					if dir != "" {
						full = dir + "/" + rest
					}
					if !seen[full] {
						seen[full] = true
						dirs = append(dirs, full)
					}
				}
			}
			_ = drows.Close()
			sort.Strings(dirs)
		}
	}
	crumbs := []string{}
	if dir != "" {
		cur := ""
		for _, part := range strings.Split(dir, "/") {
			if cur == "" {
				cur = part
			} else {
				cur += "/" + part
			}
			crumbs = append(crumbs, cur)
		}
	}
	return &BrowseResult{Dir: dir, Breadcrumb: crumbs, Dirs: dirs, Items: items, Page: p.Page, PageSize: p.PageSize, Total: total}, nil
}

func cleanRelDir(d string) string {
	d = strings.Trim(strings.TrimSpace(filepath.ToSlash(d)), "/")
	if d == "." || strings.Contains(d, "..") {
		return ""
	}
	return d
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func (s *Store) GetMedia(ctx context.Context, id int64) (Media, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+mediaCols+` FROM media WHERE id=?`, id)
	m, err := scanMedia(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Media{}, ErrNotFound
	}
	return m, err
}

var ErrNotFound = errors.New("not found")

func (s *Store) MediaPaths(ctx context.Context, ids []int64) (map[int64]Media, error) {
	out := map[int64]Media{}
	if len(ids) == 0 {
		return out, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+mediaCols+` FROM media WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		out[m.ID] = m
	}
	return out, rows.Err()
}

func (s *Store) MarkMissingPath(ctx context.Context, id int64) {
	_, _ = s.db.ExecContext(ctx, `UPDATE media SET status='missing' WHERE id=? AND status!='organized'`, id)
}

func (s *Store) Auditf(ctx context.Context, action, format string, a ...any) {
	s.Audit(ctx, action, fmt.Sprintf(format, a...))
}
