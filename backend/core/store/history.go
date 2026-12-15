package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// HistoryLimit is how many chapters a user's reading history keeps.
const HistoryLimit = 50

// History accesses the reading_history table: the chapters a user opened.
type History struct {
	db *sql.DB
}

func NewHistory(db *sql.DB) *History {
	return &History{db: db}
}

// Visit is one chapter in a user's history. Title and cover come from the
// Catalog Service.
type Visit struct {
	MangaID   string
	ChapterID string
	Chapter   string
	ReadAt    int64 // Unix seconds
}

// List returns the newest visits first, at most limit of them.
func (r *History) List(ctx context.Context, userID int64, limit int) ([]Visit, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT manga_id, chapter_id, chapter, read_at FROM reading_history
		 WHERE user_id = ? ORDER BY read_at DESC, rowid DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("list history: %w", err)
	}
	defer rows.Close()
	visits := []Visit{}
	for rows.Next() {
		var v Visit
		if err := rows.Scan(&v.MangaID, &v.ChapterID, &v.Chapter, &v.ReadAt); err != nil {
			return nil, err
		}
		visits = append(visits, v)
	}
	return visits, rows.Err()
}

// Record puts a chapter at the top of the history (opening it again moves it
// up) and trims the history to HistoryLimit. The caller checks with the
// catalog that the manga exists.
func (r *History) Record(ctx context.Context, userID int64, mangaID, chapterID, chapter string) (Visit, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Visit{}, err
	}
	defer tx.Rollback()

	v := Visit{MangaID: mangaID, ChapterID: chapterID, Chapter: chapter, ReadAt: time.Now().Unix()}
	// Delete then insert, so the row also gets a new rowid: two visits in the
	// same second still come out newest first.
	if _, err := tx.ExecContext(ctx, `DELETE FROM reading_history WHERE user_id = ? AND chapter_id = ?`, userID, chapterID); err != nil {
		return v, fmt.Errorf("record history: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO reading_history (user_id, manga_id, chapter_id, chapter, read_at) VALUES (?, ?, ?, ?, ?)`,
		userID, mangaID, chapterID, chapter, v.ReadAt); err != nil {
		return v, fmt.Errorf("record history: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM reading_history WHERE user_id = ? AND rowid NOT IN (
			SELECT rowid FROM reading_history WHERE user_id = ? ORDER BY read_at DESC, rowid DESC LIMIT ?)`,
		userID, userID, HistoryLimit); err != nil {
		return v, fmt.Errorf("trim history: %w", err)
	}
	return v, tx.Commit()
}

// Clear deletes a user's whole history.
func (r *History) Clear(ctx context.Context, userID int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM reading_history WHERE user_id = ?`, userID)
	return err
}
