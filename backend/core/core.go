// Package core is the Gin backend's application layer. It owns the backend's
// SQLite file (users, user_library, reading_history), runs the account and
// library logic in-process, publishes events on an in-process bus for the
// TCP, UDP and WebSocket servers, and reads manga data from the separate
// Catalog Service over gRPC.
package core

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
	"mangahub/backend/core/store"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/grpcclient"
	"mangahub/pkg/models"
)

// Core bundles the backend's data and services. Auth and Library run in this
// process: the HTTP, TCP and WebSocket code call their methods directly, with
// the caller's verified claims in the context (auth.WithClaims). Only the
// Catalog Service is reached over the network, with gRPC.
type Core struct {
	Auth    *AuthService
	Library *LibraryService
	Events  *Broker

	db       *sql.DB
	accounts *store.Accounts
	library  *store.Library
	history  *store.History
	catalog  pb.MangaServiceClient
	timeout  time.Duration
	tokens   *auth.TokenManager
	log      *slog.Logger
}

// Open opens the backend database at dbPath. catalog is the gRPC client of
// the Catalog Service; every call to it gets the timeout deadline.
func Open(dbPath string, catalog pb.MangaServiceClient, timeout time.Duration, tokens *auth.TokenManager, log *slog.Logger) (*Core, error) {
	db, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	c := &Core{
		Events:   NewBroker(log),
		db:       db,
		accounts: store.NewAccounts(db),
		library:  store.NewLibrary(db),
		history:  store.NewHistory(db),
		catalog:  catalog,
		timeout:  timeout,
		tokens:   tokens,
		log:      log,
	}
	c.Auth = &AuthService{accounts: c.accounts, tokens: tokens, log: log}
	c.Library = &LibraryService{core: c}
	return c, nil
}

// Close ends the event subscriptions and releases the database.
func (c *Core) Close() error {
	c.Events.Close()
	return c.db.Close()
}

// Bootstrap creates the admin account if it does not exist.
func (c *Core) Bootstrap(ctx context.Context, adminUser, adminPass string) error {
	hash, err := auth.HashPassword(adminPass)
	if err != nil {
		return err
	}
	created, err := c.accounts.EnsureAdmin(ctx, adminUser, hash)
	if err != nil {
		return fmt.Errorf("create admin: %w", err)
	}
	if created {
		c.log.Info("admin account created", "username", adminUser)
	}
	return nil
}

// Catalog returns the Catalog Service client for read calls made by the
// HTTP handlers.
func (c *Core) Catalog() pb.MangaServiceClient { return c.catalog }

// CatalogTimeout is the deadline of every call to the Catalog Service.
func (c *Core) CatalogTimeout() time.Duration { return c.timeout }

// manga fetches one manga from the Catalog Service. The call has its own
// deadline, so a stopped catalog gives Unavailable or DeadlineExceeded
// within c.timeout instead of a hang.
func (c *Core) manga(ctx context.Context, id string) (models.Manga, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	m, err := c.catalog.GetManga(ctx, &pb.GetMangaRequest{Id: id})
	if err != nil {
		return models.Manga{}, catalogError(err)
	}
	return MangaFromPB(m), nil
}

// catalogError keeps NotFound and InvalidArgument as they are and turns
// every transport problem into Unavailable, which the HTTP layer answers
// with 503.
func catalogError(err error) error {
	switch status.Code(err) {
	case codes.NotFound, codes.InvalidArgument, codes.FailedPrecondition:
		return err
	case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled:
		return status.Error(codes.Unavailable, "the catalog service is unavailable, try again shortly")
	default:
		return status.Errorf(codes.Unavailable, "catalog service error: %s", status.Convert(err).Message())
	}
}

// MangaFromPB converts the catalog's message to the shared model.
func MangaFromPB(m *pb.Manga) models.Manga {
	return models.Manga{
		ID: m.GetId(), Title: m.GetTitle(), Author: m.GetAuthor(), Genres: m.GetGenres(), Status: m.GetStatus(),
		TotalChapters: int(m.GetTotalChapters()), Description: m.GetDescription(), CoverURL: m.GetCoverUrl(),
		AddedAt: m.GetAddedAtUnix(), UpdatedAt: m.GetUpdatedAtUnix(),
	}
}

// serviceContext carries a service token for catalog calls that change data.
// grpcclient.WithToken replaces any authorization already in ctx, so the
// catalog always sees the backend's service identity here, never a user's.
func (c *Core) serviceContext(ctx context.Context) (context.Context, error) {
	token, err := c.tokens.Issue(0, "backend", auth.RoleService)
	if err != nil {
		return ctx, err
	}
	return grpcclient.WithToken(ctx, token), nil
}
