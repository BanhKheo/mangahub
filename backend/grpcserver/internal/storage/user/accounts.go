// Package user contains the core's SQLite access for accounts and reading progress.
package user

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"mangahub/backend/grpcserver/internal/storage/database"
)

// Accounts accesses the users table in the core's SQLite database.
type Accounts struct {
	db *sql.DB
}

func NewAccounts(db *sql.DB) *Accounts {
	return &Accounts{db: db}
}

type User struct {
	ID           int64
	Username     string
	Email        string
	PasswordHash string
	Role         string
	CreatedAt    int64 // Unix seconds
}

const userColumns = `id, username, COALESCE(email, ''), password_hash, role, CAST(strftime('%s', created_at) AS INTEGER)`

// Create inserts a user and returns it with its id. A taken username or
// email gives database.ErrConflict.
func (r *Accounts) Create(ctx context.Context, u User) (User, error) {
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
func (r *Accounts) UsernameTaken(ctx context.Context, username string) (bool, error) {
	return r.exists(ctx, `SELECT 1 FROM users WHERE username = ?`, username)
}

func (r *Accounts) EmailTaken(ctx context.Context, email string) (bool, error) {
	return r.exists(ctx, `SELECT 1 FROM users WHERE email = ?`, email)
}

func (r *Accounts) exists(ctx context.Context, query string, arg any) (bool, error) {
	var one int
	err := r.db.QueryRowContext(ctx, query, arg).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// FindByLogin looks a user up by username or email, ignoring case.
func (r *Accounts) FindByLogin(ctx context.Context, login string) (User, error) {
	var u User
	err := r.db.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE username = ? OR email = ? LIMIT 1`, login, login).
		Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return u, database.ErrNotFound
	}
	return u, err
}

// FindByID returns one user or database.ErrNotFound.
func (r *Accounts) FindByID(ctx context.Context, id int64) (User, error) {
	var u User
	err := r.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id).
		Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return u, database.ErrNotFound
	}
	return u, err
}

// EnsureAdmin creates the admin account if no user has that name yet.
func (r *Accounts) EnsureAdmin(ctx context.Context, username, passwordHash string) (created bool, err error) {
	res, err := r.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO users (username, password_hash, role) VALUES (?, ?, 'admin')`, username, passwordHash)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
