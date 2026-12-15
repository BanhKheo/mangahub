package core

import (
	"context"
	"regexp"
	"strings"

	"mangahub/backend/core/store"
	"mangahub/backend/internal/rpc"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/models"
)

// A chapter id is a MangaDex UUID today; any short id of letters, digits and
// dashes is accepted so other sources can be added later.
var chapterIDRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// GetHistory lists the chapters the caller opened, newest first (R-4, P-6).
func (s *LibraryService) GetHistory(ctx context.Context, req *pb.GetHistoryRequest) (*pb.GetHistoryResponse, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	limit := int(req.GetLimit())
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
	resp := &pb.GetHistoryResponse{}
	for _, v := range visits {
		resp.Items = append(resp.Items, visitToPB(v, titles[v.MangaID]))
	}
	return resp, nil
}

// RecordHistory notes that the caller opened a chapter.
func (s *LibraryService) RecordHistory(ctx context.Context, req *pb.RecordHistoryRequest) (*pb.HistoryEntry, error) {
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
	m, err := s.core.manga(ctx, req.GetMangaId())
	if err != nil {
		return nil, err
	}
	v, err := s.core.history.Record(ctx, c.UserID, m.ID, req.GetChapterId(), label)
	if err != nil {
		return nil, rpc.Internal(s.core.log, "record history", err)
	}
	return visitToPB(v, &m), nil
}

// ClearHistory deletes the caller's reading history.
func (s *LibraryService) ClearHistory(ctx context.Context, _ *pb.ClearHistoryRequest) (*pb.ClearHistoryResponse, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.core.history.Clear(ctx, c.UserID); err != nil {
		return nil, rpc.Internal(s.core.log, "clear history", err)
	}
	return &pb.ClearHistoryResponse{}, nil
}

func visitToPB(v store.Visit, m *models.Manga) *pb.HistoryEntry {
	out := &pb.HistoryEntry{
		MangaId:    v.MangaID,
		MangaTitle: v.MangaID,
		ChapterId:  v.ChapterID,
		Chapter:    v.Chapter,
		ReadAtUnix: v.ReadAt,
	}
	if m != nil {
		out.MangaTitle, out.CoverUrl = m.Title, m.CoverURL
	}
	return out
}
