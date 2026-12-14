// Package database opens the SQLite database and creates its schema. Only
// the gRPC server opens it; the other servers go through gRPC.
package database

import (
	"database/sql"
	"errors"
	"fmt"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("already exists")
)

// Schema follows the project specification, plus a role and email for users
// and a rating for library entries, plus the reading history. Statements are
// idempotent so Open can run them on every start; columns added later are in
// columnMigrations.
const Schema = `
CREATE TABLE IF NOT EXISTS users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT NOT NULL UNIQUE COLLATE NOCASE,
    email         TEXT UNIQUE COLLATE NOCASE,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'user',
    created_at    TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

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

CREATE TABLE IF NOT EXISTS user_progress (
    user_id         INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    manga_id        TEXT NOT NULL REFERENCES manga(id) ON DELETE CASCADE,
    current_chapter INTEGER NOT NULL DEFAULT 0,
    status          TEXT NOT NULL,
    rating          INTEGER NOT NULL DEFAULT 0,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, manga_id)
);

CREATE TABLE IF NOT EXISTS reading_history (
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    manga_id   TEXT NOT NULL REFERENCES manga(id) ON DELETE CASCADE,
    chapter_id TEXT NOT NULL,
    chapter    TEXT NOT NULL DEFAULT '',
    read_at    INTEGER NOT NULL, -- Unix seconds
    PRIMARY KEY (user_id, chapter_id)
);

CREATE INDEX IF NOT EXISTS idx_manga_title ON manga(title COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_progress_manga ON user_progress(manga_id);
CREATE INDEX IF NOT EXISTS idx_history_user ON reading_history(user_id, read_at DESC);
`

// columnMigrations add columns that came after the first schema. SQLite has
// no "ADD COLUMN IF NOT EXISTS", so Open checks each one first.
var columnMigrations = []struct{ table, column, ddl, backfill string }{
	{"manga", "added_at", `ALTER TABLE manga ADD COLUMN added_at INTEGER NOT NULL DEFAULT 0`,
		`UPDATE manga SET added_at = CAST(strftime('%s', 'now') AS INTEGER) WHERE added_at = 0`},
	{"manga", "updated_at", `ALTER TABLE manga ADD COLUMN updated_at INTEGER NOT NULL DEFAULT 0`,
		`UPDATE manga SET updated_at = added_at WHERE updated_at = 0`},
}

// Indexes on migrated columns, created after the columns exist.
const lateIndexes = `
CREATE INDEX IF NOT EXISTS idx_manga_updated ON manga(updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_manga_added ON manga(added_at DESC);
`

// Open opens (creating if needed) the SQLite file at path and applies the
// schema. WAL mode lets readers run while a write is in progress, and
// immediate transactions make concurrent writers wait instead of failing.
func Open(path string) (*sql.DB, error) {
	dsn := path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(8)
	if _, err := db.Exec(Schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB) error {
	for _, m := range columnMigrations {
		has, err := hasColumn(db, m.table, m.column)
		if err != nil {
			return fmt.Errorf("inspect %s: %w", m.table, err)
		}
		if !has {
			if _, err := db.Exec(m.ddl); err != nil {
				return fmt.Errorf("add %s.%s: %w", m.table, m.column, err)
			}
		}
		if _, err := db.Exec(m.backfill); err != nil {
			return fmt.Errorf("fill %s.%s: %w", m.table, m.column, err)
		}
	}
	if _, err := db.Exec(lateIndexes); err != nil {
		return fmt.Errorf("create indexes: %w", err)
	}
	return nil
}

func hasColumn(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// IsUniqueViolation reports whether err comes from a UNIQUE or PRIMARY KEY constraint.
func IsUniqueViolation(err error) bool {
	var e *sqlite.Error
	if !errors.As(err, &e) {
		return false
	}
	return e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE || e.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
}
