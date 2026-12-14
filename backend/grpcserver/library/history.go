package library

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/grpcserver/internal/rpc"
	"mangahub/backend/grpcserver/internal/storage/database"
	"mangahub/backend/grpcserver/internal/storage/user"
	pb "mangahub/gen/mangahubpb"
)

// A chapter id is a MangaDex UUID today; any short id of letters, digits and
// dashes is accepted so other sources can be added later.
var chapterIDRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// GetHistory lists the chapters the caller opened, newest first (R-4, P-6).
func (s *Service) GetHistory(ctx context.Context, req *pb.GetHistoryRequest) (*pb.GetHistoryResponse, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	limit := int(req.GetLimit())
	if limit < 0 || limit > user.HistoryLimit {
		return nil, rpc.Invalid("limit must be 0-%d", user.HistoryLimit)
	}
	if limit == 0 {
		limit = user.HistoryLimit
	}
	visits, err := s.history.List(ctx, c.UserID, limit)
	if err != nil {
		return nil, rpc.Internal(s.log, "list history", err)
	}
	resp := &pb.GetHistoryResponse{}
	for _, v := range visits {
		resp.Items = append(resp.Items, visitToPB(v))
	}
	return resp, nil
}

// RecordHistory notes that the caller opened a chapter.
func (s *Service) RecordHistory(ctx context.Context, req *pb.RecordHistoryRequest) (*pb.HistoryEntry, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	label := strings.TrimSpace(req.GetChapter())
	switch {
	case req.GetMangaId() == "":
		return nil, rpc.Invalid("manga_id is required")
	case !chapterIDRe.MatchString(req.GetChapterId()):
		return nil, rpc.Invalid("chapter_id must be 1-64 letters, digits or dashes")
	case len(label) > 32:
		return nil, rpc.Invalid("chapter label is too long")
	}
	v, err := s.history.Record(ctx, c.UserID, req.GetMangaId(), req.GetChapterId(), label)
	if errors.Is(err, database.ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "manga %q not found", req.GetMangaId())
	}
	if err != nil {
		return nil, rpc.Internal(s.log, "record history", err)
	}
	return visitToPB(v), nil
}

// ClearHistory deletes the caller's reading history.
func (s *Service) ClearHistory(ctx context.Context, _ *pb.ClearHistoryRequest) (*pb.ClearHistoryResponse, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.history.Clear(ctx, c.UserID); err != nil {
		return nil, rpc.Internal(s.log, "clear history", err)
	}
	return &pb.ClearHistoryResponse{}, nil
}

func visitToPB(v user.Visit) *pb.HistoryEntry {
	return &pb.HistoryEntry{
		MangaId:    v.MangaID,
		MangaTitle: v.MangaTitle,
		CoverUrl:   v.CoverURL,
		ChapterId:  v.ChapterID,
		Chapter:    v.Chapter,
		ReadAtUnix: v.ReadAt,
	}
}
