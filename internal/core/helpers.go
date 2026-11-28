package core

import (
	"context"
	"log/slog"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "mangahub/gen/mangahubpb"
	"mangahub/internal/auth"
	"mangahub/internal/user"
	"mangahub/pkg/models"
)

// currentUser returns the claims of a logged-in user. Service tokens have
// no user behind them, so they cannot use per-user methods.
func currentUser(ctx context.Context) (*auth.Claims, error) {
	c, ok := auth.ClaimsFrom(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "login required")
	}
	if c.UserID <= 0 {
		return nil, status.Error(codes.PermissionDenied, "this method needs a user token")
	}
	return c, nil
}

func requireRole(ctx context.Context, roles ...string) (*auth.Claims, error) {
	c, ok := auth.ClaimsFrom(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "login required")
	}
	for _, r := range roles {
		if c.Role == r {
			return c, nil
		}
	}
	return nil, status.Errorf(codes.PermissionDenied, "this action requires the %s role", strings.Join(roles, " or "))
}

// internal logs the real error and hides it from the caller.
func internal(log *slog.Logger, op string, err error) error {
	log.Error(op+" failed", "error", err)
	return status.Error(codes.Internal, "internal error, please try again")
}

func invalid(format string, args ...any) error {
	return status.Errorf(codes.InvalidArgument, format, args...)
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

func userToPB(u user.User) *pb.User {
	return &pb.User{Id: u.ID, Username: u.Username, Role: u.Role, Email: u.Email, CreatedAtUnix: u.CreatedAt}
}
