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
	ID           int64   `json:"id"`
	SourceID     string  `json:"source_id"`
	RelPath      string  `json:"rel_path"`
	Name         string  `json:"name"`
	Title        string  `json:"title"`
	CustomTitle  bool    `json:"custom_title,omitempty"`
	OrgTag       string  `json:"org_tag"`
	OrgStars     int     `json:"org_stars"`
	RandomSuffix bool    `json:"random_suffix,omitempty"`
	PlayCount    int     `json:"play_count,omitempty"`
	Size         int64   `json:"size"`
	Mtime        int64   `json:"mtime"`
	Ext          string  `json:"ext"`
	Kind         string  `json:"kind"`
	Duration     float64 `json:"duration"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	Rating       int     `json:"rating"`
	RatedAt      int64   `json:"rated_at"`
	Watched      bool    `json:"watched"`
	WatchedAt    int64   `json:"watched_at"`
	Position     float64 `json:"position"`
	Status       string  `json:"status"`
	Organized    bool    `json:"organized"`
	OrganizedTo  string  `json:"organized_to"`
	OrganizedAt  int64   `json:"organized_at,omitempty"`
}

type SourceStat struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Path           string `json:"path"`
	Enabled        bool   `json:"enabled"`
	Total          int    `json:"total"`
	Watched        int    `json:"watched"`
	Watching       int    `json:"watching"`
	Rated          int    `json:"rated"`
	WatchedUnrated int    `json:"watched_unrated"`
	Organized      int    `json:"organized"`
	Missing        int    `json:"missing"`
}

type TagStat struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// Store manages dual SQLite pools (1 immediate-lock writer + N concurrent readers in WAL mode).
type Store struct {
	db  *sql.DB // write pool (serialized, MaxOpenConns=1)
	rdb *sql.DB // read pool (concurrent WAL readers, MaxOpenConns=8)
}

func Open(dbPath string) (*Store, error) {
	inMem := dbPath == ":memory:" || strings.HasPrefix(dbPath, "file::memory:")
	if !inMem {
		if err := ensureDir(filepath.Dir(dbPath)); err != nil {
			return nil, err
		}
	}
	wDSN := dbPath + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_pragma=temp_store(MEMORY)&_txlock=immediate"
	wdb, err := sql.Open("sqlite", wDSN)
	if err != nil {
		return nil, err
	}
	wdb.SetMaxOpenConns(1)
	wdb.SetMaxIdleConns(1)

	s := &Store{db: wdb, rdb: wdb}
	if err := s.migrate(); err != nil {
		_ = wdb.Close()
		return nil, err
	}
	if !inMem {
		rDSN := dbPath + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=query_only(1)&_pragma=temp_store(MEMORY)&_pragma=mmap_size(67108864)"
		rdb, err := sql.Open("sqlite", rDSN)
		if err != nil {
			_ = wdb.Close()
			return nil, err
		}
		rdb.SetMaxOpenConns(8)
		rdb.SetMaxIdleConns(4)
		s.rdb = rdb
	}
	return s, nil
}

func ensureDir(d string) error {
	return mkdirAll(d)
}

func (s *Store) Close() error {
	var rerr error
	if s.rdb != nil && s.rdb != s.db {
		rerr = s.rdb.Close()
	}
	werr := s.db.Close()
	if werr != nil {
		return werr
	}
	return rerr
}

func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
PRAGMA journal_mode = WAL;
PRAGMA synchronous = NORMAL;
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
  random_suffix INTEGER NOT NULL DEFAULT 0,
  play_count INTEGER NOT NULL DEFAULT 0,
  UNIQUE(source_id, rel_path)
);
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
	if err != nil {
		return err
	}
	for _, stmt := range []string{
		`ALTER TABLE media ADD COLUMN org_tag TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE media ADD COLUMN org_stars INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE media ADD COLUMN title TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE media ADD COLUMN random_suffix INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE media ADD COLUMN play_count INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE organize_item ADD COLUMN src_root TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE organize_item ADD COLUMN target_root TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE organize_batch ADD COLUMN total INTEGER NOT NULL DEFAULT 0`,
	} {
		_, _ = s.db.Exec(stmt)
	}
	for _, idx := range []string{
		`CREATE INDEX IF NOT EXISTS idx_media_state ON media(status, watched, rating)`,
		`CREATE INDEX IF NOT EXISTS idx_media_scan ON media(source_id, size, mtime_ns)`,
		`CREATE INDEX IF NOT EXISTS idx_media_inode ON media(source_id, inode)`,
		`CREATE INDEX IF NOT EXISTS idx_media_parent ON media(source_id, parent_dir)`,
		`CREATE INDEX IF NOT EXISTS idx_media_browse ON media(source_id, status, parent_dir)`,
		`CREATE INDEX IF NOT EXISTS idx_media_tag ON media(org_tag) WHERE org_tag <> ''`,
		`CREATE INDEX IF NOT EXISTS idx_organize_item_batch ON organize_item(batch_id)`,
		`CREATE INDEX IF NOT EXISTS idx_transcode_media ON transcode(media_id)`,
	} {
		if _, ierr := s.db.Exec(idx); ierr != nil {
			return ierr
		}
	}
	return nil
}

func (s *Store) SyncSources(ctx context.Context, sources []config.Source, baseDir string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, src := range sources {
		p := config.ResolvePath(filepath.Join(baseDir, "config.toml"), src.Path)
		_, err := tx.ExecContext(ctx, `INSERT INTO source(id,name,path,enabled) VALUES(?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET name=excluded.name, path=excluded.path, enabled=excluded.enabled`,
			src.ID, src.Name, p, boolInt(src.Enabled))
		if err != nil {
			return err
		}
	}
	if len(sources) == 0 {
		_, _ = tx.ExecContext(ctx, `DELETE FROM source`)
		_, _ = tx.ExecContext(ctx, `DELETE FROM media`)
		_, _ = tx.ExecContext(ctx, `DELETE FROM transcode`)
	} else {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(sources)), ",")
		args := make([]any, 0, len(sources))
		for _, src := range sources {
			args = append(args, src.ID)
		}
		_, _ = tx.ExecContext(ctx, `DELETE FROM source WHERE id NOT IN (`+ph+`)`, args...)
		_, _ = tx.ExecContext(ctx, `DELETE FROM media WHERE source_id NOT IN (`+ph+`)`, args...)
		_, _ = tx.ExecContext(ctx, `DELETE FROM transcode WHERE media_id NOT IN (SELECT id FROM media)`)
	}
	return tx.Commit()
}

func (s *Store) SourceStats(ctx context.Context) ([]SourceStat, error) {
	rows, err := s.rdb.QueryContext(ctx, `
SELECT s.id, s.name, s.path, s.enabled,
 COALESCE(SUM(CASE WHEN m.id IS NOT NULL AND m.status NOT IN ('deleted','organized') THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN m.id IS NOT NULL AND m.status NOT IN ('deleted','organized') AND m.watched=1 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN m.id IS NOT NULL AND m.status NOT IN ('deleted','organized') AND m.watched=0 AND m.position>0 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN m.id IS NOT NULL AND m.status NOT IN ('deleted','organized') AND m.rating>0 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN m.id IS NOT NULL AND m.status NOT IN ('deleted','organized') AND m.watched=1 AND m.rating=0 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN m.id IS NOT NULL AND m.status!='deleted' AND (m.organized=1 OR m.status='organized') THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN m.id IS NOT NULL AND m.status='missing' THEN 1 ELSE 0 END),0)
FROM source s LEFT JOIN media m ON m.source_id=s.id
GROUP BY s.id ORDER BY s.name, s.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []SourceStat{}
	for rows.Next() {
		var st SourceStat
		var en int
		if err := rows.Scan(&st.ID, &st.Name, &st.Path, &en, &st.Total, &st.Watched, &st.Watching, &st.Rated, &st.WatchedUnrated, &st.Organized, &st.Missing); err != nil {
			return nil, err
		}
		st.Enabled = en != 0
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) ListTags(ctx context.Context, sourceID string, limit int) ([]TagStat, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT org_tag, COUNT(*) AS cnt FROM media WHERE status!='deleted' AND org_tag<>''`
	var args []any
	if sourceID != "" {
		q += ` AND source_id=?`
		args = append(args, sourceID)
	}
	q += ` GROUP BY org_tag ORDER BY cnt DESC, org_tag ASC LIMIT ?`
	args = append(args, limit)
	rows, err := s.rdb.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []TagStat{}
	for rows.Next() {
		var ts TagStat
		if err := rows.Scan(&ts.Tag, &ts.Count); err != nil {
			return nil, err
		}
		out = append(out, ts)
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

func applyScanItem(ctx context.Context, tx *sql.Tx, sourceID string, it ScanItem, gen int64) (bool, error) {
	parent := path.Dir(it.RelPath)
	if parent == "." || parent == "/" {
		parent = ""
	}
	var id, size, mtime int64
	var status string
	err := tx.QueryRowContext(ctx, `SELECT id,size,mtime_ns,status FROM media WHERE source_id=? AND rel_path=?`, sourceID, it.RelPath).Scan(&id, &size, &mtime, &status)
	if err == nil {
		// If the path was previously deleted or move-organized out, treat a newly appearing file on disk as fresh.
		if status == "deleted" || status == "organized" {
			_, err = tx.ExecContext(ctx, `UPDATE media SET size=?,mtime_ns=?,inode=?,parent_dir=?,ext=?,last_scan=?,
				status='present',deleted_at=0,duration=0,width=0,height=0,
				rating=0,rated_at=0,watched=0,watched_at=0,position=0,
				organized=0,organized_to='',organized_at=0,
				org_tag='',org_stars=0,title='',random_suffix=0,play_count=0 WHERE id=?`,
				it.Size, it.MtimeNS, it.Inode, parent, it.Ext, gen, id)
			_, _ = tx.ExecContext(ctx, `DELETE FROM transcode WHERE media_id=?`, id)
			return true, err
		}
		modified := size != it.Size || mtime != it.MtimeNS
		if modified {
			_, err = tx.ExecContext(ctx, `UPDATE media SET size=?,mtime_ns=?,inode=?,parent_dir=?,ext=?,last_scan=?,status='present',deleted_at=0,duration=0,width=0,height=0 WHERE id=?`,
				it.Size, it.MtimeNS, it.Inode, parent, it.Ext, gen, id)
			_, _ = tx.ExecContext(ctx, `UPDATE transcode SET status='stale' WHERE media_id=? AND status='done'`, id)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE media SET inode=?,parent_dir=?,ext=?,last_scan=?,status='present',deleted_at=0 WHERE id=?`,
				it.Inode, parent, it.Ext, gen, id)
		}
		return modified || status != "present", err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if it.Inode != 0 {
		// Only match rows not yet seen in the current scan generation so hardlinks in the same source
		// do not overwrite each other's rel_path.
		var oldID int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM media WHERE source_id=? AND inode=? AND size=? AND status NOT IN ('deleted','organized') AND last_scan<>? LIMIT 1`,
			sourceID, it.Inode, it.Size, gen).Scan(&oldID)
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE media SET rel_path=?,parent_dir=?,mtime_ns=?,ext=?,last_scan=?,status='present' WHERE id=?`,
				it.RelPath, parent, it.MtimeNS, it.Ext, gen, oldID)
			return true, err
		} else if !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO media(source_id,rel_path,parent_dir,size,mtime_ns,inode,ext,last_scan)
		VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(source_id,rel_path) DO UPDATE SET size=excluded.size,mtime_ns=excluded.mtime_ns,
		inode=excluded.inode,parent_dir=excluded.parent_dir,ext=excluded.ext,last_scan=excluded.last_scan,
		status='present',deleted_at=0,rating=0,watched=0,position=0,organized=0,organized_to='',organized_at=0,org_tag='',org_stars=0,title='',random_suffix=0,play_count=0`,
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

// PurgeOldDeleted removes tombstoned deleted rows older than maxAge along with orphaned transcode rows.
func (s *Store) PurgeOldDeleted(ctx context.Context, maxAge time.Duration) (int64, error) {
	cutoff := time.Now().Add(-maxAge).Unix()
	r, err := s.db.ExecContext(ctx, `DELETE FROM media WHERE status='deleted' AND deleted_at>0 AND deleted_at<?`, cutoff)
	if err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	if n > 0 {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM transcode WHERE media_id NOT IN (SELECT id FROM media)`)
	}
	return n, nil
}

func (s *Store) SetSetting(ctx context.Context, k, v string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO setting(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v)
	return err
}

func (s *Store) GetSetting(ctx context.Context, k string) (string, bool, error) {
	var v string
	err := s.rdb.QueryRowContext(ctx, `SELECT value FROM setting WHERE key=?`, k).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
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

const mediaCols = `id,source_id,rel_path,size,mtime_ns,ext,duration,width,height,rating,rated_at,watched,watched_at,position,status,organized,organized_to,organized_at,org_tag,org_stars,title,random_suffix,play_count`

func scanMedia(rows interface{ Scan(...any) error }) (Media, error) {
	var m Media
	var watched, org, rndSuffix int
	err := rows.Scan(&m.ID, &m.SourceID, &m.RelPath, &m.Size, &m.Mtime, &m.Ext, &m.Duration, &m.Width, &m.Height,
		&m.Rating, &m.RatedAt, &watched, &m.WatchedAt, &m.Position, &m.Status, &org, &m.OrganizedTo, &m.OrganizedAt,
		&m.OrgTag, &m.OrgStars, &m.Title, &rndSuffix, &m.PlayCount)
	if err != nil {
		return m, err
	}
	m.Watched = watched != 0
	m.Organized = org != 0
	m.RandomSuffix = rndSuffix != 0
	m.Name = path.Base(m.RelPath)
	if m.Title != "" {
		m.CustomTitle = true
	} else {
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
	qTrim := strings.TrimSpace(p.Q)
	where := []string{"source_id=?", "status!='deleted'"}
	args := []any{p.SourceID}
	if qTrim != "" {
		like := "%" + escapeLike(qTrim) + "%"
		if dir != "" {
			where = append(where, `(parent_dir=? OR rel_path LIKE ? ESCAPE '\')`)
			args = append(args, dir, escapeLike(dir+"/")+"%")
		}
		where = append(where, `(rel_path LIKE ? ESCAPE '\' OR title LIKE ? ESCAPE '\' OR org_tag LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like)
	} else if dir != "" {
		where = append(where, "parent_dir=?")
		args = append(args, dir)
	} else {
		where = append(where, "parent_dir=''")
	}

	// Move-organized files (status='organized') leave the source disk and are hidden unless explicitly filtering 'organized'.
	// Copy-organized files remain on disk and follow keep_organized_in_list unless explicitly filtering 'organized'.
	if p.Filter == "organized" {
		where = append(where, "(organized=1 OR status='organized')")
	} else {
		where = append(where, "status!='organized'")
		if !p.KeepOrganized {
			where = append(where, "organized=0")
		}
	}

	switch p.Filter {
	case "unwatched":
		where = append(where, "watched=0 AND position=0")
	case "watching":
		where = append(where, "watched=0 AND position>0")
	case "watched":
		where = append(where, "watched=1")
	case "unrated":
		where = append(where, "rating=0")
	case "rated":
		where = append(where, "rating>0")
	case "missing":
		where = append(where, "status='missing'")
	}
	clause := strings.Join(where, " AND ")
	var total int
	if err := s.rdb.QueryRowContext(ctx, `SELECT COUNT(*) FROM media WHERE `+clause, args...).Scan(&total); err != nil {
		return nil, err
	}
	orderCol := map[string]string{
		"name":       "rel_path",
		"size":       "size",
		"mtime":      "mtime_ns",
		"rating":     "rating",
		"duration":   "duration",
		"watched_at": "watched_at",
		"rated_at":   "rated_at",
		"play_count": "play_count",
	}[p.Sort]
	if orderCol == "" {
		orderCol = "rel_path"
	}
	dirOrder := "ASC"
	if p.Order == "desc" {
		dirOrder = "DESC"
	}
	query := `SELECT ` + mediaCols + ` FROM media WHERE ` + clause + ` ORDER BY ` + orderCol + ` ` + dirOrder + `, id ASC LIMIT ? OFFSET ?`
	qargs := append(append([]any{}, args...), p.PageSize, (p.Page-1)*p.PageSize)
	rows, err := s.rdb.QueryContext(ctx, query, qargs...)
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
	if qTrim == "" {
		prefix := ""
		if dir != "" {
			prefix = dir + "/"
		}
		dirWhere := `source_id=? AND status!='deleted' AND parent_dir LIKE ? ESCAPE '\'`
		if p.Filter != "organized" {
			dirWhere += ` AND status!='organized'`
			if !p.KeepOrganized {
				dirWhere += ` AND organized=0`
			}
		} else {
			dirWhere += ` AND (organized=1 OR status='organized')`
		}
		drows, err := s.rdb.QueryContext(ctx, `SELECT DISTINCT parent_dir FROM media WHERE `+dirWhere+` ORDER BY parent_dir`, p.SourceID, escapeLike(prefix)+"%")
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
	row := s.rdb.QueryRowContext(ctx, `SELECT `+mediaCols+` FROM media WHERE id=?`, id)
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
	rows, err := s.rdb.QueryContext(ctx, `SELECT `+mediaCols+` FROM media WHERE id IN (`+placeholders+`)`, args...)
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
	_, _ = s.db.ExecContext(ctx, `UPDATE media SET status='missing' WHERE id=? AND status NOT IN ('organized','deleted')`, id)
}

func (s *Store) Auditf(ctx context.Context, action, format string, a ...any) {
	s.Audit(ctx, action, fmt.Sprintf(format, a...))
}
