// Package user stores accounts and reading lists (the user_progress table).
package user

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"mangahub/pkg/database"
)

type User struct {
	ID           int64
	Username     string
	Email        string
	PasswordHash string
	Role         string
	CreatedAt    int64 // Unix seconds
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

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const userColumns = `id, username, COALESCE(email, ''), password_hash, role, CAST(strftime('%s', created_at) AS INTEGER)`

// Create inserts a user and returns it with its id. A taken username or
// email gives database.ErrConflict.
func (r *Repository) Create(ctx context.Context, u User) (User, error) {
	var email any
	if u.Email != "" {
		email = u.Email
	}
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO users (username, email, password_hash, role) VALUES (?, ?, ?, ?)
		 RETURNING id, CAST(strftime('%s', created_at) AS INTEGER)`,
		u.Username, email, u.PasswordHash, u.Role).Scan(&u.ID, &u.CreatedAt)
	if database.IsUniqueViolation(err) {
		return u, database.ErrConflict
	}
	if err != nil {
		return u, fmt.Errorf("create user: %w", err)
	}
	return u, nil
}

// UsernameTaken and EmailTaken let Register say which field conflicts.
func (r *Repository) UsernameTaken(ctx context.Context, username string) (bool, error) {
	return r.exists(ctx, `SELECT 1 FROM users WHERE username = ?`, username)
}

func (r *Repository) EmailTaken(ctx context.Context, email string) (bool, error) {
	return r.exists(ctx, `SELECT 1 FROM users WHERE email = ?`, email)
}

func (r *Repository) exists(ctx context.Context, query string, arg any) (bool, error) {
	var one int
	err := r.db.QueryRowContext(ctx, query, arg).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// FindByLogin looks a user up by username or email, ignoring case.
func (r *Repository) FindByLogin(ctx context.Context, login string) (User, error) {
	var u User
	err := r.db.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE username = ? OR email = ? LIMIT 1`, login, login).
		Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return u, database.ErrNotFound
	}
	return u, err
}

// EnsureAdmin creates the admin account if no user has that name yet.
func (r *Repository) EnsureAdmin(ctx context.Context, username, passwordHash string) (created bool, err error) {
	res, err := r.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO users (username, password_hash, role) VALUES (?, ?, 'admin')`, username, passwordHash)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

const entryColumns = `p.manga_id, m.title, p.status, p.current_chapter, m.total_chapters, p.rating,
	CAST(strftime('%s', p.updated_at) AS INTEGER)`

// Library lists a user's entries, most recently updated first. An empty
// status lists every entry.
func (r *Repository) Library(ctx context.Context, userID int64, status string) ([]Entry, error) {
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
func (r *Repository) Entry(ctx context.Context, userID int64, mangaID string) (Entry, error) {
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
func (r *Repository) AddEntry(ctx context.Context, userID int64, e Entry) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO user_progress (user_id, manga_id, current_chapter, status, rating) VALUES (?, ?, ?, ?, ?)`,
		userID, e.MangaID, e.CurrentChapter, e.Status, e.Rating)
	if database.IsUniqueViolation(err) {
		return database.ErrConflict
	}
	return err
}

// UpdateEntry overwrites chapter, status and rating and stamps updated_at.
func (r *Repository) UpdateEntry(ctx context.Context, userID int64, e Entry) error {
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
func (r *Repository) RemoveEntry(ctx context.Context, userID int64, mangaID string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM user_progress WHERE user_id = ? AND manga_id = ?`, userID, mangaID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return database.ErrNotFound
	}
	return nil
}
