package core

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "mangahub/gen/mangahubpb"
	"mangahub/internal/auth"
	"mangahub/internal/user"
	"mangahub/pkg/database"
	"mangahub/pkg/models"
	"mangahub/pkg/utils"
)

// Upper bound for chapters of a manga whose chapter count is unknown (0).
const maxUnknownChapters = 100000

type libraryServer struct {
	pb.UnimplementedLibraryServiceServer
	*Service
}

// GetLibrary lists the caller's reading list, optionally one status only.
func (s *libraryServer) GetLibrary(ctx context.Context, req *pb.GetLibraryRequest) (*pb.GetLibraryResponse, error) {
	c, err := currentUser(ctx)
	if err != nil {
		return nil, err
	}
	st := ""
	if req.GetStatus() != "" {
		if st = models.NormalizeLibraryStatus(req.GetStatus()); st == "" {
			return nil, invalid("unknown status %q", req.GetStatus())
		}
	}
	entries, err := s.users.Library(ctx, c.UserID, st)
	if err != nil {
		return nil, internal(s.log, "list library", err)
	}
	resp := &pb.GetLibraryResponse{}
	for _, e := range entries {
		resp.Items = append(resp.Items, entryToPB(e))
	}
	return resp, nil
}

// AddToLibrary adds a manga to the caller's reading list (UC-005).
func (s *libraryServer) AddToLibrary(ctx context.Context, req *pb.AddToLibraryRequest) (*pb.LibraryEntry, error) {
	c, err := currentUser(ctx)
	if err != nil {
		return nil, err
	}
	m, err := s.manga.Get(ctx, req.GetMangaId())
	if errors.Is(err, database.ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "manga %q not found", req.GetMangaId())
	}
	if err != nil {
		return nil, internal(s.log, "get manga", err)
	}

	st := models.StatusPlanToRead
	if req.GetStatus() != "" {
		if st = models.NormalizeLibraryStatus(req.GetStatus()); st == "" {
			return nil, invalid("unknown status %q", req.GetStatus())
		}
	}
	chapter := req.GetCurrentChapter()
	if st == models.StatusCompleted && chapter == 0 && m.Status == models.MangaCompleted {
		chapter = int32(m.TotalChapters)
	}
	if err := checkChapter(chapter, m); err != nil {
		return nil, err
	}
	if err := checkRating(req.GetRating()); err != nil {
		return nil, err
	}

	err = s.users.AddEntry(ctx, c.UserID, user.Entry{MangaID: m.ID, Status: st, CurrentChapter: chapter, Rating: req.GetRating()})
	if errors.Is(err, database.ErrConflict) {
		return nil, status.Errorf(codes.AlreadyExists, "%s is already in your library, update it instead", m.Title)
	}
	if err != nil {
		return nil, internal(s.log, "add entry", err)
	}
	return s.publishEntry(ctx, c, m.ID, pb.EventType_EVENT_TYPE_LIBRARY_ADDED, "")
}

// UpdateProgress changes chapter, status or rating of a library entry and
// broadcasts the change to the user's devices (UC-006, UC-016). Fields that
// are not set keep their value.
func (s *libraryServer) UpdateProgress(ctx context.Context, req *pb.UpdateProgressRequest) (*pb.LibraryEntry, error) {
	c, err := currentUser(ctx)
	if err != nil {
		return nil, err
	}
	e, err := s.users.Entry(ctx, c.UserID, req.GetMangaId())
	if errors.Is(err, database.ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "manga %q is not in your library, add it first", req.GetMangaId())
	}
	if err != nil {
		return nil, internal(s.log, "get entry", err)
	}
	m, err := s.manga.Get(ctx, e.MangaID)
	if err != nil {
		return nil, internal(s.log, "get manga", err)
	}

	if req.Status != nil {
		if e.Status = models.NormalizeLibraryStatus(req.GetStatus()); e.Status == "" {
			return nil, invalid("unknown status %q", req.GetStatus())
		}
		if e.Status == models.StatusCompleted && req.CurrentChapter == nil && m.Status == models.MangaCompleted {
			e.CurrentChapter = int32(m.TotalChapters)
		}
	}
	if req.CurrentChapter != nil {
		if err := checkChapter(req.GetCurrentChapter(), m); err != nil {
			return nil, err
		}
		e.CurrentChapter = req.GetCurrentChapter()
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
		if err := checkRating(req.GetRating()); err != nil {
			return nil, err
		}
		e.Rating = req.GetRating()
	}

	if err := s.users.UpdateEntry(ctx, c.UserID, e); err != nil {
		return nil, internal(s.log, "update entry", err)
	}
	return s.publishEntry(ctx, c, e.MangaID, pb.EventType_EVENT_TYPE_PROGRESS_UPDATED, utils.Truncate(req.GetSource(), 40))
}

// RemoveFromLibrary deletes a manga from the caller's reading list.
func (s *libraryServer) RemoveFromLibrary(ctx context.Context, req *pb.RemoveFromLibraryRequest) (*pb.RemoveFromLibraryResponse, error) {
	c, err := currentUser(ctx)
	if err != nil {
		return nil, err
	}
	err = s.users.RemoveEntry(ctx, c.UserID, req.GetMangaId())
	if errors.Is(err, database.ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "manga %q is not in your library", req.GetMangaId())
	}
	if err != nil {
		return nil, internal(s.log, "remove entry", err)
	}
	return &pb.RemoveFromLibraryResponse{}, nil
}

// publishEntry reloads the entry, publishes it as an event and returns it.
func (s *libraryServer) publishEntry(ctx context.Context, c *auth.Claims, mangaID string, typ pb.EventType, source string) (*pb.LibraryEntry, error) {
	e, err := s.users.Entry(ctx, c.UserID, mangaID)
	if err != nil {
		return nil, internal(s.log, "reload entry", err)
	}
	entry := entryToPB(e)
	s.broker.Publish(&pb.Event{
		Type:     typ,
		AtUnix:   time.Now().Unix(),
		Progress: &pb.ProgressUpdated{UserId: c.UserID, Username: c.Username, Entry: entry, Source: source},
	})
	return entry, nil
}

func checkChapter(chapter int32, m models.Manga) error {
	limit := int32(m.TotalChapters)
	if limit == 0 {
		limit = maxUnknownChapters
	}
	if chapter < 0 || chapter > limit {
		return invalid("chapter %d is out of range for %s, valid range: 0-%d", chapter, m.Title, limit)
	}
	return nil
}

func checkRating(r int32) error {
	if r < 0 || r > 10 {
		return invalid("rating must be 1-10 (0 = no rating)")
	}
	return nil
}
