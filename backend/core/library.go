package core

import (
	"context"
	"errors"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
	"mangahub/backend/core/store"
	"mangahub/backend/internal/rpc"
	"mangahub/backend/internal/sqlitedb"
	"mangahub/pkg/models"
	"mangahub/pkg/utils"
)

// LibraryService manages each user's reading list (F03). Entries live in the
// backend's user_library table; titles and chapter counts come from the
// Catalog Service.
type LibraryService struct {
	core *Core
}

// GetLibrary lists the caller's reading list, optionally one status only.
// When the catalog is down the list is still returned, with the manga id as
// title and an unknown chapter count.
func (s *LibraryService) GetLibrary(ctx context.Context, status string) ([]LibraryEntry, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	st := ""
	if status != "" {
		if st = models.NormalizeLibraryStatus(status); st == "" {
			return nil, rpc.Invalid("unknown status %q", status)
		}
	}
	entries, err := s.core.library.List(ctx, c.UserID, st)
	if err != nil {
		return nil, rpc.Internal(s.core.log, "list library", err)
	}
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.MangaID
	}
	titles := s.core.lookup(ctx, ids)
	out := make([]LibraryEntry, len(entries))
	for i, e := range entries {
		out[i] = entryFrom(e, titles[e.MangaID])
	}
	return out, nil
}

// Entries lists the caller's library rows without asking the catalog for
// titles and chapter counts (MangaTitle is the manga id, TotalChapters 0).
// The manga handlers use it: they already hold the manga they attach the
// entries to, so GetLibrary's catalog call per entry would be wasted.
func (s *LibraryService) Entries(ctx context.Context) ([]LibraryEntry, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := s.core.library.List(ctx, c.UserID, "")
	if err != nil {
		return nil, rpc.Internal(s.core.log, "list library", err)
	}
	out := make([]LibraryEntry, len(entries))
	for i, e := range entries {
		out[i] = entryFrom(e, nil)
	}
	return out, nil
}

// AddToLibrary adds a manga to the caller's reading list.
func (s *LibraryService) AddToLibrary(ctx context.Context, req AddToLibraryRequest) (LibraryEntry, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return LibraryEntry{}, err
	}
	if req.MangaID == "" {
		return LibraryEntry{}, rpc.Invalid("manga_id is required")
	}
	m, err := s.core.manga(ctx, req.MangaID)
	if err != nil {
		return LibraryEntry{}, err
	}

	st := models.StatusPlanToRead
	if req.Status != "" {
		if st = models.NormalizeLibraryStatus(req.Status); st == "" {
			return LibraryEntry{}, rpc.Invalid("unknown status %q", req.Status)
		}
	}
	chapter := req.CurrentChapter
	if st == models.StatusCompleted && chapter == 0 && m.Status == models.MangaCompleted {
		chapter = int32(m.TotalChapters)
	}
	if err := checkChapter(chapter, m); err != nil {
		return LibraryEntry{}, err
	}
	if err := checkRating(req.Rating); err != nil {
		return LibraryEntry{}, err
	}

	err = s.core.library.AddEntry(ctx, c.UserID, store.Entry{MangaID: m.ID, Status: st, CurrentChapter: chapter, Rating: req.Rating})
	if errors.Is(err, sqlitedb.ErrConflict) {
		return LibraryEntry{}, status.Errorf(codes.AlreadyExists, "%s is already in your library, update it instead", m.Title)
	}
	if err != nil {
		return LibraryEntry{}, rpc.Internal(s.core.log, "add entry", err)
	}
	return s.publishEntry(ctx, c, m, EventLibraryAdded,
		utils.Truncate(req.Source, 40), utils.Truncate(req.OriginSession, 40))
}

// UpdateProgress changes chapter, status or rating of a library entry (F03).
// Only after the database update succeeds is the change published, and the
// TCP server pushes it to the user's other sessions. Fields that are not set
// keep their value.
func (s *LibraryService) UpdateProgress(ctx context.Context, req UpdateProgressRequest) (LibraryEntry, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return LibraryEntry{}, err
	}
	e, err := s.core.library.Entry(ctx, c.UserID, req.MangaID)
	if errors.Is(err, sqlitedb.ErrNotFound) {
		return LibraryEntry{}, status.Errorf(codes.NotFound, "manga %q is not in your library, add it first", req.MangaID)
	}
	if err != nil {
		return LibraryEntry{}, rpc.Internal(s.core.log, "get entry", err)
	}
	// The chapter limit comes from the catalog; without it the update is
	// refused rather than checked against stale data.
	m, err := s.core.manga(ctx, e.MangaID)
	if err != nil {
		return LibraryEntry{}, err
	}

	if req.Status != nil {
		if e.Status = models.NormalizeLibraryStatus(*req.Status); e.Status == "" {
			return LibraryEntry{}, rpc.Invalid("unknown status %q", *req.Status)
		}
		if e.Status == models.StatusCompleted && req.CurrentChapter == nil && m.Status == models.MangaCompleted {
			e.CurrentChapter = int32(m.TotalChapters)
		}
	}
	if req.CurrentChapter != nil {
		if err := checkChapter(*req.CurrentChapter, m); err != nil {
			return LibraryEntry{}, err
		}
		e.CurrentChapter = *req.CurrentChapter
		if req.Status == nil {
			// Starting a planned manga means reading it; reaching the last
			// chapter of a finished series means completing it.
			if e.Status == models.StatusPlanToRead && e.CurrentChapter > 0 {
				e.Status = models.StatusReading
			}
			if m.Status == models.MangaCompleted && m.TotalChapters > 0 && int(e.CurrentChapter) == m.TotalChapters {
				e.Status = models.StatusCompleted
			}
		}
	}
	if req.Rating != nil {
		if err := checkRating(*req.Rating); err != nil {
			return LibraryEntry{}, err
		}
		e.Rating = *req.Rating
	}

	if err := s.core.library.UpdateEntry(ctx, c.UserID, e); err != nil {
		return LibraryEntry{}, rpc.Internal(s.core.log, "update entry", err)
	}
	return s.publishEntry(ctx, c, m, EventProgressUpdated,
		utils.Truncate(req.Source, 40), utils.Truncate(req.OriginSession, 40))
}

// RemoveFromLibrary deletes a manga from the caller's reading list.
func (s *LibraryService) RemoveFromLibrary(ctx context.Context, mangaID string) error {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return err
	}
	err = s.core.library.RemoveEntry(ctx, c.UserID, mangaID)
	if errors.Is(err, sqlitedb.ErrNotFound) {
		return status.Errorf(codes.NotFound, "manga %q is not in your library", mangaID)
	}
	if err != nil {
		return rpc.Internal(s.core.log, "remove entry", err)
	}
	return nil
}

// publishEntry reloads the saved entry (with its new version), publishes it
// as an event and returns it.
func (s *LibraryService) publishEntry(ctx context.Context, c *auth.Claims, m models.Manga, typ EventType, source, origin string) (LibraryEntry, error) {
	e, err := s.core.library.Entry(ctx, c.UserID, m.ID)
	if err != nil {
		return LibraryEntry{}, rpc.Internal(s.core.log, "reload entry", err)
	}
	entry := entryFrom(e, &m)
	s.core.Events.Publish(&Event{
		Type: typ,
		At:   time.Now().Unix(),
		Progress: &ProgressEvent{UserID: c.UserID, Username: c.Username, Entry: entry,
			Source: source, OriginSession: origin},
	})
	return entry, nil
}

// lookup fetches several manga from the catalog at once. Missing ones (an
// unknown id or a catalog that does not answer) are left out of the map.
func (c *Core) lookup(ctx context.Context, ids []string) map[string]*models.Manga {
	out := map[string]*models.Manga{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			if m, err := c.manga(ctx, id); err == nil {
				mu.Lock()
				out[id] = &m
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return out
}

// entryFrom joins a library row with its manga; m may be nil when the
// catalog could not be reached.
func entryFrom(e store.Entry, m *models.Manga) LibraryEntry {
	out := LibraryEntry{
		MangaID:        e.MangaID,
		MangaTitle:     e.MangaID,
		Status:         e.Status,
		CurrentChapter: e.CurrentChapter,
		Rating:         e.Rating,
		UpdatedAt:      e.UpdatedAt,
		Version:        e.Version,
	}
	if m != nil {
		out.MangaTitle = m.Title
		out.TotalChapters = int32(m.TotalChapters)
	}
	return out
}
