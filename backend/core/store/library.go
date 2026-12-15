package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"mangahub/backend/internal/sqlitedb"
)

// Library accesses the user_library table.
type Library struct {
	db *sql.DB
}

func NewLibrary(db *sql.DB) *Library {
	return &Library{db: db}
}

// Entry is one manga in a user's library. Title and chapter count come from
// the Catalog Service, not from this table.
type Entry struct {
	MangaID        string
	Status         string
	CurrentChapter int32
	Rating         int32
	Version        int64
	UpdatedAt      int64 // Unix seconds
}

const entryColumns = `manga_id, status, current_chapter, rating, version, CAST(strftime('%s', updated_at) AS INTEGER)`

func scanEntry(s interface{ Scan(...any) error }) (Entry, error) {
	var e Entry
	err := s.Scan(&e.MangaID, &e.Status, &e.CurrentChapter, &e.Rating, &e.Version, &e.UpdatedAt)
	return e, err
}

// List returns a user's entries, most recently updated first. An empty
// status lists every entry.
func (r *Library) List(ctx context.Context, userID int64, status string) ([]Entry, error) {
	query := `SELECT ` + entryColumns + ` FROM user_library WHERE user_id = ?`
	args := []any{userID}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	rows, err := r.db.QueryContext(ctx, query+` ORDER BY updated_at DESC, manga_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list library: %w", err)
	}
	defer rows.Close()
	entries := []Entry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// Entry returns one library entry or sqlitedb.ErrNotFound.
func (r *Library) Entry(ctx context.Context, userID int64, mangaID string) (Entry, error) {
	e, err := scanEntry(r.db.QueryRowContext(ctx,
		`SELECT `+entryColumns+` FROM user_library WHERE user_id = ? AND manga_id = ?`, userID, mangaID))
	if errors.Is(err, sql.ErrNoRows) {
		return e, sqlitedb.ErrNotFound
	}
	return e, err
}

// AddEntry inserts a library entry with version 1; sqlitedb.ErrConflict if
// the user already has this manga (the primary key forbids duplicates).
func (r *Library) AddEntry(ctx context.Context, userID int64, e Entry) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO user_library (user_id, manga_id, current_chapter, status, rating) VALUES (?, ?, ?, ?, ?)`,
		userID, e.MangaID, e.CurrentChapter, e.Status, e.Rating)
	if sqlitedb.IsUniqueViolation(err) {
		return sqlitedb.ErrConflict
	}
	return err
}

// UpdateEntry overwrites chapter, status and rating, stamps updated_at and
// adds one to version, all in one statement.
func (r *Library) UpdateEntry(ctx context.Context, userID int64, e Entry) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE user_library SET current_chapter = ?, status = ?, rating = ?, version = version + 1,
		 updated_at = CURRENT_TIMESTAMP WHERE user_id = ? AND manga_id = ?`,
		e.CurrentChapter, e.Status, e.Rating, userID, e.MangaID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sqlitedb.ErrNotFound
	}
	return nil
}

// RemoveEntry deletes a library entry; sqlitedb.ErrNotFound if there is none.
func (r *Library) RemoveEntry(ctx context.Context, userID int64, mangaID string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM user_library WHERE user_id = ? AND manga_id = ?`, userID, mangaID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sqlitedb.ErrNotFound
	}
	return nil
}

// Followers returns the users who have a manga in their library and have
// not dropped it: they get its chapter releases.
func (r *Library) Followers(ctx context.Context, mangaID, dropped string) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT user_id FROM user_library WHERE manga_id = ? AND status != ? ORDER BY user_id`, mangaID, dropped)
	if err != nil {
		return nil, fmt.Errorf("find followers: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
