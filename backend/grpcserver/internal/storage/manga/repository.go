// Package manga stores the manga catalog in SQLite and loads the JSON seed files.
package manga

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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
	Query  string // matched against title, author and id
	Genre  string
	Status string
	Limit  int
	Offset int
}

const columns = `id, title, author, genres, status, total_chapters, description, cover_url`

// Search returns one page of matching manga ordered by title, and the total
// number of matches.
func (r *Repository) Search(ctx context.Context, f Filter) ([]models.Manga, int, error) {
	var where []string
	var args []any
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + escapeLike(strings.ToLower(q)) + "%"
		where = append(where, `(lower(title) LIKE ? ESCAPE '\' OR lower(author) LIKE ? ESCAPE '\' OR id LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like)
	}
	if g := strings.TrimSpace(f.Genre); g != "" {
		where = append(where, `EXISTS (SELECT 1 FROM json_each(manga.genres) WHERE lower(value) = lower(?))`)
		args = append(args, g)
	}
	if s := strings.TrimSpace(f.Status); s != "" {
		where = append(where, `status = ?`)
		args = append(args, strings.ToLower(s))
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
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
		`SELECT `+columns+` FROM manga`+cond+` ORDER BY title COLLATE NOCASE LIMIT ? OFFSET ?`,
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
	for _, m := range list {
		genres, _ := json.Marshal(m.Genres)
		res, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO manga (`+columns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			m.ID, m.Title, m.Author, string(genres), m.Status, m.TotalChapters, m.Description, m.CoverURL)
		if err != nil {
			return 0, fmt.Errorf("insert %s: %w", m.ID, err)
		}
		n, _ := res.RowsAffected()
		added += int(n)
	}
	return added, tx.Commit()
}

// ReleaseChapter adds one chapter to a manga and returns the updated manga and
// the users following it (everyone with it in their library, except dropped).
func (r *Repository) ReleaseChapter(ctx context.Context, id string) (models.Manga, []int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return models.Manga{}, nil, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `UPDATE manga SET total_chapters = total_chapters + 1 WHERE id = ?`, id)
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
	if err := s.Scan(&m.ID, &m.Title, &m.Author, &genres, &m.Status, &m.TotalChapters, &m.Description, &m.CoverURL); err != nil {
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
