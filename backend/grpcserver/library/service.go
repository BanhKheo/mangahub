package library

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
	"mangahub/backend/grpcserver/events"
	"mangahub/backend/grpcserver/internal/rpc"
	"mangahub/backend/grpcserver/internal/storage/database"
	"mangahub/backend/grpcserver/internal/storage/manga"
	"mangahub/backend/grpcserver/internal/storage/user"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/models"
	"mangahub/pkg/utils"
)

type Service struct {
	pb.UnimplementedLibraryServiceServer
	library *user.Library
	history *user.History
	manga   *manga.Repository
	broker  *events.Broker
	log     *slog.Logger
}

func New(library *user.Library, history *user.History, catalog *manga.Repository, broker *events.Broker, log *slog.Logger) *Service {
	return &Service{library: library, history: history, manga: catalog, broker: broker, log: log}
}

// GetLibrary lists the caller's reading list, optionally one status only.
func (s *Service) GetLibrary(ctx context.Context, req *pb.GetLibraryRequest) (*pb.GetLibraryResponse, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	st := ""
	if req.GetStatus() != "" {
		if st = models.NormalizeLibraryStatus(req.GetStatus()); st == "" {
			return nil, rpc.Invalid("unknown status %q", req.GetStatus())
		}
	}
	entries, err := s.library.List(ctx, c.UserID, st)
	if err != nil {
		return nil, rpc.Internal(s.log, "list library", err)
	}
	resp := &pb.GetLibraryResponse{}
	for _, e := range entries {
		resp.Items = append(resp.Items, entryToPB(e))
	}
	return resp, nil
}

// AddToLibrary adds a manga to the caller's reading list (UC-005).
func (s *Service) AddToLibrary(ctx context.Context, req *pb.AddToLibraryRequest) (*pb.LibraryEntry, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	m, err := s.manga.Get(ctx, req.GetMangaId())
	if errors.Is(err, database.ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "manga %q not found", req.GetMangaId())
	}
	if err != nil {
		return nil, rpc.Internal(s.log, "get manga", err)
	}

	st := models.StatusPlanToRead
	if req.GetStatus() != "" {
		if st = models.NormalizeLibraryStatus(req.GetStatus()); st == "" {
			return nil, rpc.Invalid("unknown status %q", req.GetStatus())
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

	err = s.library.AddEntry(ctx, c.UserID, user.Entry{MangaID: m.ID, Status: st, CurrentChapter: chapter, Rating: req.GetRating()})
	if errors.Is(err, database.ErrConflict) {
		return nil, status.Errorf(codes.AlreadyExists, "%s is already in your library, update it instead", m.Title)
	}
	if err != nil {
		return nil, rpc.Internal(s.log, "add entry", err)
	}
	return s.publishEntry(ctx, c, m.ID, pb.EventType_EVENT_TYPE_LIBRARY_ADDED, "", "")
}

// UpdateProgress changes chapter, status or rating of a library entry and
// broadcasts the change to the user's devices (UC-006, UC-016). Fields that
// are not set keep their value.
func (s *Service) UpdateProgress(ctx context.Context, req *pb.UpdateProgressRequest) (*pb.LibraryEntry, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	e, err := s.library.Entry(ctx, c.UserID, req.GetMangaId())
	if errors.Is(err, database.ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "manga %q is not in your library, add it first", req.GetMangaId())
	}
	if err != nil {
		return nil, rpc.Internal(s.log, "get entry", err)
	}
	m, err := s.manga.Get(ctx, e.MangaID)
	if err != nil {
		return nil, rpc.Internal(s.log, "get manga", err)
	}

	if req.Status != nil {
		if e.Status = models.NormalizeLibraryStatus(req.GetStatus()); e.Status == "" {
			return nil, rpc.Invalid("unknown status %q", req.GetStatus())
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

	if err := s.library.UpdateEntry(ctx, c.UserID, e); err != nil {
		return nil, rpc.Internal(s.log, "update entry", err)
	}
	return s.publishEntry(ctx, c, e.MangaID, pb.EventType_EVENT_TYPE_PROGRESS_UPDATED,
		utils.Truncate(req.GetSource(), 40), utils.Truncate(req.GetOriginSession(), 40))
}

// RemoveFromLibrary deletes a manga from the caller's reading list.
func (s *Service) RemoveFromLibrary(ctx context.Context, req *pb.RemoveFromLibraryRequest) (*pb.RemoveFromLibraryResponse, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	err = s.library.RemoveEntry(ctx, c.UserID, req.GetMangaId())
	if errors.Is(err, database.ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "manga %q is not in your library", req.GetMangaId())
	}
	if err != nil {
		return nil, rpc.Internal(s.log, "remove entry", err)
	}
	return &pb.RemoveFromLibraryResponse{}, nil
}

// publishEntry reloads the entry, publishes it as an event and returns it.
func (s *Service) publishEntry(ctx context.Context, c *auth.Claims, mangaID string, typ pb.EventType, source, origin string) (*pb.LibraryEntry, error) {
	e, err := s.library.Entry(ctx, c.UserID, mangaID)
	if err != nil {
		return nil, rpc.Internal(s.log, "reload entry", err)
	}
	entry := entryToPB(e)
	s.broker.Publish(&pb.Event{
		Type:     typ,
		AtUnix:   time.Now().Unix(),
		Progress: &pb.ProgressUpdated{UserId: c.UserID, Username: c.Username, Entry: entry, Source: source, OriginSession: origin},
	})
	return entry, nil
}

func entryToPB(e user.Entry) *pb.LibraryEntry {
	return &pb.LibraryEntry{
		MangaId:        e.MangaID,
		MangaTitle:     e.MangaTitle,
		Status:         e.Status,
		CurrentChapter: e.CurrentChapter,
		TotalChapters:  e.TotalChapters,
		Rating:         e.Rating,
		UpdatedAtUnix:  e.UpdatedAt,
	}
}
