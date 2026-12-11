// Package manga stores the manga catalog in SQLite and loads the JSON seed files.
package manga

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"mangahub/backend/grpcserver/internal/storage/database"
	"mangahub/pkg/models"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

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
func (r *Repository) Search(ctx context.Context, f Filter) ([]models.Manga, int, error) {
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

// Get returns one manga or database.ErrNotFound.
func (r *Repository) Get(ctx context.Context, id string) (models.Manga, error) {
	m, err := scan(r.db.QueryRowContext(ctx, `SELECT `+columns+` FROM manga WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return m, database.ErrNotFound
	}
	return m, err
}

// InsertMissing adds the manga whose id is not in the database yet and
// returns how many were added. Existing rows are left alone so data changed at
// runtime (released chapters) survives a restart.
func (r *Repository) InsertMissing(ctx context.Context, list []models.Manga) (int, error) {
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

// ReleaseChapter adds one chapter to a manga, stamps updated_at, and returns the updated manga and
// the users following it (everyone with it in their library, except dropped).
func (r *Repository) ReleaseChapter(ctx context.Context, id string) (models.Manga, []int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return models.Manga{}, nil, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `UPDATE manga SET total_chapters = total_chapters + 1, updated_at = ? WHERE id = ?`, time.Now().Unix(), id)
	if err != nil {
		return models.Manga{}, nil, fmt.Errorf("release chapter: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.Manga{}, nil, database.ErrNotFound
	}
	m, err := scan(tx.QueryRowContext(ctx, `SELECT `+columns+` FROM manga WHERE id = ?`, id))
	if err != nil {
		return m, nil, err
	}
	rows, err := tx.QueryContext(ctx,
		`SELECT user_id FROM user_progress WHERE manga_id = ? AND status != ? ORDER BY user_id`, id, models.StatusDropped)
	if err != nil {
		return m, nil, fmt.Errorf("find followers: %w", err)
	}
	defer rows.Close()
	var followers []int64
	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			return m, nil, err
		}
		followers = append(followers, uid)
	}
	if err := rows.Err(); err != nil {
		return m, nil, err
	}
	return m, followers, tx.Commit()
}

// Related returns titles sharing at least one genre with manga id, most
// shared genres first, then most chapters. userID > 0 leaves out the titles
// in that user's library. The total counts every match.
func (r *Repository) Related(ctx context.Context, id string, userID int64, limit, offset int) ([]models.Manga, int, error) {
	m, err := r.Get(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	genres, _ := json.Marshal(m.Genres)
	// shared is computed in a subquery so WHERE and ORDER BY can use it.
	inner := `SELECT ` + columns + `, (SELECT COUNT(*) FROM json_each(manga.genres) g
			WHERE lower(g.value) IN (SELECT lower(value) FROM json_each(?))) AS shared
		FROM manga WHERE id != ? AND id NOT IN (SELECT manga_id FROM user_progress WHERE user_id = ?)`
	args := []any{string(genres), id, userID}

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
func (r *Repository) Count(ctx context.Context) (int, error) {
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
