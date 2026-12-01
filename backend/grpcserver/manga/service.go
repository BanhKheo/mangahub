package manga

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
	"mangahub/backend/grpcserver/events"
	"mangahub/backend/grpcserver/internal/rpc"
	"mangahub/backend/grpcserver/internal/storage/database"
	"mangahub/backend/grpcserver/internal/storage/manga"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/models"
)

type Service struct {
	pb.UnimplementedMangaServiceServer
	manga  *manga.Repository
	broker *events.Broker
	log    *slog.Logger
}

func New(catalog *manga.Repository, broker *events.Broker, log *slog.Logger) *Service {
	return &Service{manga: catalog, broker: broker, log: log}
}

// SearchManga matches title, author or id, filtered by genre and status (UC-003, UC-015).
func (s *Service) SearchManga(ctx context.Context, req *pb.SearchMangaRequest) (*pb.SearchMangaResponse, error) {
	if len(req.GetQuery()) > 100 || len(req.GetGenre()) > 50 {
		return nil, rpc.Invalid("query too long")
	}
	if req.GetLimit() < 0 || req.GetLimit() > manga.MaxLimit || req.GetOffset() < 0 {
		return nil, rpc.Invalid("limit must be 0-%d and offset must not be negative", manga.MaxLimit)
	}
	st := strings.ToLower(strings.TrimSpace(req.GetStatus()))
	if st != "" && !models.ValidMangaStatus(st) {
		return nil, rpc.Invalid("status must be ongoing, completed, hiatus or cancelled")
	}
	items, total, err := s.manga.Search(ctx, manga.Filter{
		Query:  req.GetQuery(),
		Genre:  req.GetGenre(),
		Status: st,
		Limit:  int(req.GetLimit()),
		Offset: int(req.GetOffset()),
	})
	if err != nil {
		return nil, rpc.Internal(s.log, "search manga", err)
	}
	resp := &pb.SearchMangaResponse{Total: int32(total)}
	for _, m := range items {
		resp.Items = append(resp.Items, mangaToPB(m))
	}
	return resp, nil
}

// GetManga returns one manga (UC-004, UC-014).
func (s *Service) GetManga(ctx context.Context, req *pb.GetMangaRequest) (*pb.Manga, error) {
	if req.GetId() == "" {
		return nil, rpc.Invalid("id is required")
	}
	m, err := s.manga.Get(ctx, req.GetId())
	if errors.Is(err, database.ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "manga %q not found", req.GetId())
	}
	if err != nil {
		return nil, rpc.Internal(s.log, "get manga", err)
	}
	return mangaToPB(m), nil
}

// ReleaseChapter publishes the next chapter of a manga and tells its
// followers through the event stream; the UDP server turns that into
// notifications (UC-010). Admins only.
func (s *Service) ReleaseChapter(ctx context.Context, req *pb.ReleaseChapterRequest) (*pb.Manga, error) {
	admin, err := rpc.RequireRole(ctx, auth.RoleAdmin)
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
	if m.Status == models.MangaCompleted || m.Status == models.MangaCancelled {
		return nil, status.Errorf(codes.FailedPrecondition, "%s is %s, it gets no new chapters", m.Title, m.Status)
	}
	m, followers, err := s.manga.ReleaseChapter(ctx, m.ID)
	if err != nil {
		return nil, rpc.Internal(s.log, "release chapter", err)
	}
	s.log.Info("chapter released", "manga_id", m.ID, "chapter", m.TotalChapters,
		"followers", len(followers), "by", admin.Username)
	s.broker.Publish(&pb.Event{
		Type:   pb.EventType_EVENT_TYPE_CHAPTER_RELEASED,
		AtUnix: time.Now().Unix(),
		Chapter: &pb.ChapterReleased{
			MangaId:    m.ID,
			MangaTitle: m.Title,
			Chapter:    int32(m.TotalChapters),
			UserIds:    followers,
		},
	})
	return mangaToPB(m), nil
}

func mangaToPB(m models.Manga) *pb.Manga {
	return &pb.Manga{
		Id:            m.ID,
		Title:         m.Title,
		Author:        m.Author,
		Genres:        m.Genres,
		Status:        m.Status,
		TotalChapters: int32(m.TotalChapters),
		Description:   m.Description,
		CoverUrl:      m.CoverURL,
	}
}
