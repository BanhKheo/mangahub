package core

import (
	"context"
	"regexp"
	"strings"

	"mangahub/backend/core/store"
	"mangahub/backend/internal/rpc"
	"mangahub/pkg/models"
)

// A chapter id is a MangaDex UUID today; any short id of letters, digits and
// dashes is accepted so other sources can be added later.
var chapterIDRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// GetHistory lists the chapters the caller opened, newest first (R-4, P-6).
func (s *LibraryService) GetHistory(ctx context.Context, limit int) ([]HistoryEntry, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	if limit < 0 || limit > store.HistoryLimit {
		return nil, rpc.Invalid("limit must be 0-%d", store.HistoryLimit)
	}
	if limit == 0 {
		limit = store.HistoryLimit
	}
	visits, err := s.core.history.List(ctx, c.UserID, limit)
	if err != nil {
		return nil, rpc.Internal(s.core.log, "list history", err)
	}
	ids := make([]string, len(visits))
	for i, v := range visits {
		ids[i] = v.MangaID
	}
	titles := s.core.lookup(ctx, ids)
	out := make([]HistoryEntry, len(visits))
	for i, v := range visits {
		out[i] = historyFrom(v, titles[v.MangaID])
	}
	return out, nil
}

// RecordHistory notes that the caller opened a chapter.
func (s *LibraryService) RecordHistory(ctx context.Context, mangaID, chapterID, chapter string) (HistoryEntry, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return HistoryEntry{}, err
	}
	label := strings.TrimSpace(chapter)
	switch {
	case mangaID == "":
		return HistoryEntry{}, rpc.Invalid("manga_id is required")
	case !chapterIDRe.MatchString(chapterID):
		return HistoryEntry{}, rpc.Invalid("chapter_id must be 1-64 letters, digits or dashes")
	case len(label) > 32:
		return HistoryEntry{}, rpc.Invalid("chapter label is too long")
	}
	m, err := s.core.manga(ctx, mangaID)
	if err != nil {
		return HistoryEntry{}, err
	}
	v, err := s.core.history.Record(ctx, c.UserID, m.ID, chapterID, label)
	if err != nil {
		return HistoryEntry{}, rpc.Internal(s.core.log, "record history", err)
	}
	return historyFrom(v, &m), nil
}

// ClearHistory deletes the caller's reading history.
func (s *LibraryService) ClearHistory(ctx context.Context) error {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return err
	}
	if err := s.core.history.Clear(ctx, c.UserID); err != nil {
		return rpc.Internal(s.core.log, "clear history", err)
	}
	return nil
}

func historyFrom(v store.Visit, m *models.Manga) HistoryEntry {
	out := HistoryEntry{
		MangaID:    v.MangaID,
		MangaTitle: v.MangaID,
		ChapterID:  v.ChapterID,
		Chapter:    v.Chapter,
		ReadAt:     v.ReadAt,
	}
	if m != nil {
		out.MangaTitle, out.CoverURL = m.Title, m.CoverURL
	}
	return out
}
