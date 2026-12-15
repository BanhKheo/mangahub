// Package store is the Gin backend's SQLite access: users, user_library and
// reading_history. The manga data is not here; it belongs to the Catalog
// Service and is fetched over gRPC.
package store

import (
	"database/sql"
	"fmt"

	"mangahub/backend/internal/sqlitedb"
)

// schema follows the specification's data model. user_library's primary key
// (user_id, manga_id) stops duplicate entries; version grows by one on every
// change so clients can order the updates they receive.
const schema = `
CREATE TABLE IF NOT EXISTS users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT NOT NULL UNIQUE COLLATE NOCASE,
    email         TEXT UNIQUE COLLATE NOCASE,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'user',
    created_at    TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS user_library (
    user_id         INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    manga_id        TEXT NOT NULL,
    status          TEXT NOT NULL,
    current_chapter INTEGER NOT NULL DEFAULT 0 CHECK (current_chapter >= 0),
    rating          INTEGER NOT NULL DEFAULT 0,
    version         INTEGER NOT NULL DEFAULT 1,
    updated_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, manga_id)
);

CREATE TABLE IF NOT EXISTS reading_history (
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    manga_id   TEXT NOT NULL,
    chapter_id TEXT NOT NULL,
    chapter    TEXT NOT NULL DEFAULT '',
    read_at    INTEGER NOT NULL, -- Unix seconds
    PRIMARY KEY (user_id, chapter_id)
);

CREATE INDEX IF NOT EXISTS idx_library_manga ON user_library(manga_id);
CREATE INDEX IF NOT EXISTS idx_history_user ON reading_history(user_id, read_at DESC);
`

// Open opens (creating if needed) the backend database at path. A database
// from the earlier single-core version keeps its libraries: rows of its
// user_progress table are copied into user_library once.
func Open(path string) (*sql.DB, error) {
	db, err := sqlitedb.Open(path, schema, nil, "")
	if err != nil {
		return nil, err
	}
	var old int
	db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'user_progress'`).Scan(&old)
	if old > 0 {
		if _, err := db.Exec(`INSERT OR IGNORE INTO user_library (user_id, manga_id, status, current_chapter, rating, updated_at)
			SELECT user_id, manga_id, status, current_chapter, rating, updated_at FROM user_progress`); err != nil {
			db.Close()
			return nil, fmt.Errorf("copy old library: %w", err)
		}
	}
	return db, nil
}
