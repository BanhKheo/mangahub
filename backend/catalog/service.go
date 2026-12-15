package catalog

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
	"mangahub/backend/internal/rpc"
	"mangahub/backend/internal/sqlitedb"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/models"
)

// mangaService implements the MangaService RPCs on the catalog's own store.
type mangaService struct {
	pb.UnimplementedMangaServiceServer
	manga *Store
	log   *slog.Logger
}

// SearchManga matches title, author or id, filtered by genres, status and
// first letter, in the requested order (UC-003, UC-015).
func (s *mangaService) SearchManga(ctx context.Context, req *pb.SearchMangaRequest) (*pb.SearchMangaResponse, error) {
	genres := append([]string{req.GetGenre()}, req.GetGenres()...)
	if len(req.GetQuery()) > 100 || len(genres) > 6 {
		return nil, rpc.Invalid("query too long or more than 5 genres")
	}
	for _, g := range genres {
		if len(g) > 50 {
			return nil, rpc.Invalid("genre too long")
		}
	}
	sw := strings.ToLower(strings.TrimSpace(req.GetStartsWith()))
	if sw != "" && sw != "#" && (len(sw) != 1 || sw[0] < 'a' || sw[0] > 'z') {
		return nil, rpc.Invalid("starts_with must be one letter a-z or #")
	}
	sort := strings.ToLower(strings.TrimSpace(req.GetSort()))
	if !models.ValidSort(sort) {
		return nil, rpc.Invalid("sort must be title, chapters, updated or added")
	}
	if req.GetLimit() < 0 || req.GetLimit() > MaxLimit || req.GetOffset() < 0 {
		return nil, rpc.Invalid("limit must be 0-%d and offset must not be negative", MaxLimit)
	}
	st := strings.ToLower(strings.TrimSpace(req.GetStatus()))
	if st != "" && !models.ValidMangaStatus(st) {
		return nil, rpc.Invalid("status must be ongoing, completed, hiatus or cancelled")
	}
	items, total, err := s.manga.Search(ctx, Filter{
		Query:      req.GetQuery(),
		Genres:     genres,
		Status:     st,
		StartsWith: sw,
		Sort:       sort,
		Limit:      int(req.GetLimit()),
		Offset:     int(req.GetOffset()),
	})
	if err != nil {
		return nil, rpc.Internal(s.log, "search manga", err)
	}
	return listToPB(items, total), nil
}

// RelatedManga lists titles sharing genres with one manga, without the ids
// the backend asks to leave out (the caller's library, C-37).
func (s *mangaService) RelatedManga(ctx context.Context, req *pb.RelatedMangaRequest) (*pb.SearchMangaResponse, error) {
	if req.GetId() == "" {
		return nil, rpc.Invalid("id is required")
	}
	if req.GetLimit() < 0 || req.GetLimit() > MaxLimit || req.GetOffset() < 0 {
		return nil, rpc.Invalid("limit must be 0-%d and offset must not be negative", MaxLimit)
	}
	if len(req.GetExcludeIds()) > 500 {
		return nil, rpc.Invalid("at most 500 exclude_ids")
	}
	items, total, err := s.manga.Related(ctx, req.GetId(), req.GetExcludeIds(), int(req.GetLimit()), int(req.GetOffset()))
	if errors.Is(err, sqlitedb.ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "manga %q not found", req.GetId())
	}
	if err != nil {
		return nil, rpc.Internal(s.log, "related manga", err)
	}
	return listToPB(items, total), nil
}

func listToPB(items []models.Manga, total int) *pb.SearchMangaResponse {
	resp := &pb.SearchMangaResponse{Total: int32(total)}
	for _, m := range items {
		resp.Items = append(resp.Items, mangaToPB(m))
	}
	return resp
}

// GetManga returns one manga (UC-004, UC-014).
func (s *mangaService) GetManga(ctx context.Context, req *pb.GetMangaRequest) (*pb.Manga, error) {
	if req.GetId() == "" {
		return nil, rpc.Invalid("id is required")
	}
	m, err := s.manga.Get(ctx, req.GetId())
	if errors.Is(err, sqlitedb.ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "manga %q not found", req.GetId())
	}
	if err != nil {
		return nil, rpc.Internal(s.log, "get manga", err)
	}
	return mangaToPB(m), nil
}

// UpdateChapters sets a manga's chapter count (F06). The backend calls it
// when an admin releases a chapter, with a service token; it then tells the
// TUI clients over UDP. Errors: NotFound for an unknown id, InvalidArgument
// for a count that goes down, FailedPrecondition for a finished series.
func (s *mangaService) UpdateChapters(ctx context.Context, req *pb.UpdateChaptersRequest) (*pb.Manga, error) {
	caller, err := rpc.RequireRole(ctx, auth.RoleService, auth.RoleAdmin)
	if err != nil {
		return nil, err
	}
	if req.GetMangaId() == "" {
		return nil, rpc.Invalid("manga_id is required")
	}
	if req.GetTotalChapters() < 0 || req.GetTotalChapters() > 100000 {
		return nil, rpc.Invalid("total_chapters must be 0-100000")
	}
	m, err := s.manga.UpdateChapters(ctx, req.GetMangaId(), int(req.GetTotalChapters()))
	switch {
	case errors.Is(err, sqlitedb.ErrNotFound):
		return nil, status.Errorf(codes.NotFound, "manga %q not found", req.GetMangaId())
	case errors.Is(err, ErrSeriesClosed):
		return nil, status.Errorf(codes.FailedPrecondition, "%s is %s, it gets no new chapters", m.Title, m.Status)
	case errors.Is(err, ErrChaptersDown):
		return nil, rpc.Invalid("%s has %d chapters, the count cannot go down to %d", m.Title, m.TotalChapters, req.GetTotalChapters())
	case err != nil:
		return nil, rpc.Internal(s.log, "update chapters", err)
	}
	s.log.Info("chapter count updated", "manga_id", m.ID, "total_chapters", m.TotalChapters, "by", caller.Username)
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
		AddedAtUnix:   m.AddedAt,
		UpdatedAtUnix: m.UpdatedAt,
	}
}
