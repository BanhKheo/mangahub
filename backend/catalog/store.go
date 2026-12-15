package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"mangahub/backend/internal/sqlitedb"
	"mangahub/pkg/models"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100
)

// schema is the Catalog Service's own SQLite file: the manga table only.
// Users and libraries live in the Gin backend's file.
const schema = `
CREATE TABLE IF NOT EXISTS manga (
    id             TEXT PRIMARY KEY,
    title          TEXT NOT NULL,
    author         TEXT NOT NULL DEFAULT '',
    genres         TEXT NOT NULL DEFAULT '[]', -- JSON array as text
    status         TEXT NOT NULL,
    total_chapters INTEGER NOT NULL DEFAULT 0,
    description    TEXT NOT NULL DEFAULT '',
    cover_url      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_manga_title ON manga(title COLLATE NOCASE);
`

var migrations = []sqlitedb.Migration{
	{Table: "manga", Column: "added_at", DDL: `ALTER TABLE manga ADD COLUMN added_at INTEGER NOT NULL DEFAULT 0`,
		Backfill: `UPDATE manga SET added_at = CAST(strftime('%s', 'now') AS INTEGER) WHERE added_at = 0`},
	{Table: "manga", Column: "updated_at", DDL: `ALTER TABLE manga ADD COLUMN updated_at INTEGER NOT NULL DEFAULT 0`,
		Backfill: `UPDATE manga SET updated_at = added_at WHERE updated_at = 0`},
}

const lateIndexes = `
CREATE INDEX IF NOT EXISTS idx_manga_updated ON manga(updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_manga_added ON manga(added_at DESC);
`

// Store is the catalog's SQLite access.
type Store struct {
	db *sql.DB
}

// OpenStore opens (creating if needed) the catalog database at path.
func OpenStore(path string) (*Store, error) {
	db, err := sqlitedb.Open(path, schema, migrations, lateIndexes)
	if err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (r *Store) Close() error { return r.db.Close() }

// Filter narrows a search. Empty fields match everything.
type Filter struct {
	Query      string   // matched against title, author and id
	Genres     []string // a title must have every one (AND)
	Status     string
	StartsWith string // one letter a-z, or "#" for titles not starting with a letter
	Sort       string // models.SortTitle (default), SortChapters, SortUpdated or SortAdded
	Limit      int
	Offset     int
}

const columns = `id, title, author, genres, status, total_chapters, description, cover_url, added_at, updated_at`

// orderBy maps a sort to SQL. Ties fall back to the title so pages are stable.
var orderBy = map[string]string{
	models.SortTitle:    `title COLLATE NOCASE`,
	models.SortChapters: `total_chapters DESC, title COLLATE NOCASE`,
	models.SortUpdated:  `updated_at DESC, title COLLATE NOCASE`,
	models.SortAdded:    `added_at DESC, rowid DESC`,
}

// Search returns one page of matching manga in the filter's order, and the
// total number of matches.
func (r *Store) Search(ctx context.Context, f Filter) ([]models.Manga, int, error) {
	var where []string
	var args []any
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + escapeLike(strings.ToLower(q)) + "%"
		where = append(where, `(lower(title) LIKE ? ESCAPE '\' OR lower(author) LIKE ? ESCAPE '\' OR id LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like)
	}
	for _, g := range f.Genres {
		if g = strings.TrimSpace(g); g != "" {
			where = append(where, `EXISTS (SELECT 1 FROM json_each(manga.genres) WHERE lower(value) = lower(?))`)
			args = append(args, g)
		}
	}
	if s := strings.TrimSpace(f.Status); s != "" {
		where = append(where, `status = ?`)
		args = append(args, strings.ToLower(s))
	}
	switch sw := strings.ToLower(strings.TrimSpace(f.StartsWith)); {
	case sw == "#":
		where = append(where, `NOT (lower(substr(title, 1, 1)) BETWEEN 'a' AND 'z')`)
	case sw != "":
		where = append(where, `lower(substr(title, 1, 1)) = ?`)
		args = append(args, sw)
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	order, ok := orderBy[f.Sort]
	if !ok {
		order = orderBy[models.SortTitle]
	}

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM manga`+cond, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count manga: %w", err)
	}

	limit, offset := f.Limit, f.Offset
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	offset = max(offset, 0)
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+columns+` FROM manga`+cond+` ORDER BY `+order+` LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("search manga: %w", err)
	}
	defer rows.Close()
	items := []models.Manga{}
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, m)
	}
	return items, total, rows.Err()
}

// Get returns one manga or sqlitedb.ErrNotFound.
func (r *Store) Get(ctx context.Context, id string) (models.Manga, error) {
	m, err := scan(r.db.QueryRowContext(ctx, `SELECT `+columns+` FROM manga WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return m, sqlitedb.ErrNotFound
	}
	return m, err
}

// InsertMissing adds the manga whose id is not in the database yet and
// returns how many were added. Bootstrap calls it only on an empty catalog.
func (r *Store) InsertMissing(ctx context.Context, list []models.Manga) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	added := 0
	now := time.Now().Unix()
	for _, m := range list {
		genres, _ := json.Marshal(m.Genres)
		res, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO manga (`+columns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			m.ID, m.Title, m.Author, string(genres), m.Status, m.TotalChapters, m.Description, m.CoverURL, now, now)
		if err != nil {
			return 0, fmt.Errorf("insert %s: %w", m.ID, err)
		}
		n, _ := res.RowsAffected()
		added += int(n)
	}
	return added, tx.Commit()
}

// UpdateChapters sets a manga's chapter count and stamps updated_at, in one
// statement so two updates cannot interleave. It returns the updated manga.
// The count may not go down (ErrChaptersDown) and completed or cancelled
// series cannot change (ErrSeriesClosed).
func (r *Store) UpdateChapters(ctx context.Context, id string, total int) (models.Manga, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return models.Manga{}, err
	}
	defer tx.Rollback()
	m, err := scan(tx.QueryRowContext(ctx, `SELECT `+columns+` FROM manga WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return m, sqlitedb.ErrNotFound
	}
	if err != nil {
		return m, err
	}
	switch {
	case m.Status == models.MangaCompleted || m.Status == models.MangaCancelled:
		return m, ErrSeriesClosed
	case total < m.TotalChapters:
		return m, ErrChaptersDown
	}
	now := time.Now().Unix()
	if _, err := tx.ExecContext(ctx, `UPDATE manga SET total_chapters = ?, updated_at = ? WHERE id = ?`, total, now, id); err != nil {
		return m, fmt.Errorf("update chapters: %w", err)
	}
	m.TotalChapters, m.UpdatedAt = total, now
	return m, tx.Commit()
}

var (
	ErrSeriesClosed = errors.New("series is finished")
	ErrChaptersDown = errors.New("chapter count cannot go down")
)

// Related returns titles sharing at least one genre with manga id, most
// shared genres first, then most chapters, leaving out the ids in exclude
// (the backend passes the caller's library). The total counts every match.
func (r *Store) Related(ctx context.Context, id string, exclude []string, limit, offset int) ([]models.Manga, int, error) {
	m, err := r.Get(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	genres, _ := json.Marshal(m.Genres)
	// shared is computed in a subquery so WHERE and ORDER BY can use it.
	inner := `SELECT ` + columns + `, (SELECT COUNT(*) FROM json_each(manga.genres) g
			WHERE lower(g.value) IN (SELECT lower(value) FROM json_each(?))) AS shared
		FROM manga WHERE id != ? AND id NOT IN (SELECT value FROM json_each(?))`
	if exclude == nil {
		exclude = []string{}
	}
	skip, _ := json.Marshal(exclude)
	args := []any{string(genres), id, string(skip)}

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (`+inner+`) WHERE shared > 0`, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count related: %w", err)
	}
	if limit <= 0 {
		limit = 6
	}
	limit = min(limit, MaxLimit)
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+columns+` FROM (`+inner+`) WHERE shared > 0
		 ORDER BY shared DESC, total_chapters DESC, title COLLATE NOCASE LIMIT ? OFFSET ?`,
		append(args, limit, max(offset, 0))...)
	if err != nil {
		return nil, 0, fmt.Errorf("related manga: %w", err)
	}
	defer rows.Close()
	items := []models.Manga{}
	for rows.Next() {
		m, err := scan(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, m)
	}
	return items, total, rows.Err()
}

// Count returns the number of manga in the catalog.
func (r *Store) Count(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM manga`).Scan(&n)
	return n, err
}

type scanner interface {
	Scan(dest ...any) error
}

func scan(s scanner) (models.Manga, error) {
	var m models.Manga
	var genres string
	if err := s.Scan(&m.ID, &m.Title, &m.Author, &genres, &m.Status, &m.TotalChapters, &m.Description, &m.CoverURL, &m.AddedAt, &m.UpdatedAt); err != nil {
		return m, err
	}
	if err := json.Unmarshal([]byte(genres), &m.Genres); err != nil {
		m.Genres = nil
	}
	return m, nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
