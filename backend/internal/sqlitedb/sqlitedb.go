// Package sqlitedb opens a SQLite file for one MangaHub process. The Catalog
// Service and the Gin backend each own a separate file: neither reads the
// other's tables.
package sqlitedb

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

// Migration adds a column that came after the first schema. SQLite has no
// "ADD COLUMN IF NOT EXISTS", so Open checks for the column first.
type Migration struct {
	Table, Column, DDL string
	Backfill           string // optional statement run after the column exists
}

// Open opens (creating if needed) the SQLite file at path, runs schema,
// applies migrations, then runs after (statements that need the migrated
// columns, such as indexes). WAL mode lets readers run while a write is in
// progress, and immediate transactions make concurrent writers wait instead
// of failing.
func Open(path, schema string, migrations []Migration, after string) (*sql.DB, error) {
	dsn := path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(8)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	if err := migrate(db, migrations); err != nil {
		db.Close()
		return nil, err
	}
	if after != "" {
		if _, err := db.Exec(after); err != nil {
			db.Close()
			return nil, fmt.Errorf("create indexes: %w", err)
		}
	}
	return db, nil
}

func migrate(db *sql.DB, migrations []Migration) error {
	for _, m := range migrations {
		has, err := hasColumn(db, m.Table, m.Column)
		if err != nil {
			return fmt.Errorf("inspect %s: %w", m.Table, err)
		}
		if !has {
			if _, err := db.Exec(m.DDL); err != nil {
				return fmt.Errorf("add %s.%s: %w", m.Table, m.Column, err)
			}
		}
		if m.Backfill != "" {
			if _, err := db.Exec(m.Backfill); err != nil {
				return fmt.Errorf("fill %s.%s: %w", m.Table, m.Column, err)
			}
		}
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
