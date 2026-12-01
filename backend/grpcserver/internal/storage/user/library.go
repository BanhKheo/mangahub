package user

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"mangahub/backend/grpcserver/internal/storage/database"
)

// Library accesses the user_progress table in the core's SQLite database.
type Library struct {
	db *sql.DB
}

func NewLibrary(db *sql.DB) *Library {
	return &Library{db: db}
}

// Entry is one manga in a user's library, joined with the manga's title and
// chapter count.
type Entry struct {
	MangaID        string
	MangaTitle     string
	Status         string
	CurrentChapter int32
	TotalChapters  int32
	Rating         int32
	UpdatedAt      int64 // Unix seconds
}

const entryColumns = `p.manga_id, m.title, p.status, p.current_chapter, m.total_chapters, p.rating,
	CAST(strftime('%s', p.updated_at) AS INTEGER)`

// List returns a user's entries, most recently updated first. An empty
// status lists every entry.
func (r *Library) List(ctx context.Context, userID int64, status string) ([]Entry, error) {
	query := `SELECT ` + entryColumns + ` FROM user_progress p JOIN manga m ON m.id = p.manga_id WHERE p.user_id = ?`
	args := []any{userID}
	if status != "" {
		query += ` AND p.status = ?`
		args = append(args, status)
	}
	rows, err := r.db.QueryContext(ctx, query+` ORDER BY p.updated_at DESC, m.title`, args...)
	if err != nil {
		return nil, fmt.Errorf("list library: %w", err)
	}
	defer rows.Close()
	entries := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.MangaID, &e.MangaTitle, &e.Status, &e.CurrentChapter, &e.TotalChapters, &e.Rating, &e.UpdatedAt); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// Entry returns one library entry or database.ErrNotFound.
func (r *Library) Entry(ctx context.Context, userID int64, mangaID string) (Entry, error) {
	var e Entry
	err := r.db.QueryRowContext(ctx,
		`SELECT `+entryColumns+` FROM user_progress p JOIN manga m ON m.id = p.manga_id WHERE p.user_id = ? AND p.manga_id = ?`,
		userID, mangaID).
		Scan(&e.MangaID, &e.MangaTitle, &e.Status, &e.CurrentChapter, &e.TotalChapters, &e.Rating, &e.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return e, database.ErrNotFound
	}
	return e, err
}

// AddEntry inserts a library entry; database.ErrConflict if it already exists.
func (r *Library) AddEntry(ctx context.Context, userID int64, e Entry) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO user_progress (user_id, manga_id, current_chapter, status, rating) VALUES (?, ?, ?, ?, ?)`,
		userID, e.MangaID, e.CurrentChapter, e.Status, e.Rating)
	if database.IsUniqueViolation(err) {
		return database.ErrConflict
	}
	return err
}

// UpdateEntry overwrites chapter, status and rating and stamps updated_at.
func (r *Library) UpdateEntry(ctx context.Context, userID int64, e Entry) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE user_progress SET current_chapter = ?, status = ?, rating = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE user_id = ? AND manga_id = ?`,
		e.CurrentChapter, e.Status, e.Rating, userID, e.MangaID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return database.ErrNotFound
	}
	return nil
}

// RemoveEntry deletes a library entry; database.ErrNotFound if there is none.
func (r *Library) RemoveEntry(ctx context.Context, userID int64, mangaID string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM user_progress WHERE user_id = ? AND manga_id = ?`, userID, mangaID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return database.ErrNotFound
	}
	return nil
}
