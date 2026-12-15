package e2e

import (
	"context"
	"net/http"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/grpcclient"
)

// TestAcceptanceGRPC checks the Catalog Service contract (F06) and the
// TUI → Gin → gRPC → catalog path.
func TestAcceptanceGRPC(t *testing.T) {
	s := startWith(t, catalog)
	alice := s.register(t, "alice")
	ctx := context.Background()
	code := func(err error) codes.Code { return status.Code(err) }

	t.Run("TC-GRPC-01 health check reports SERVING", func(t *testing.T) {
		if err := s.catalog.Ping(ctx); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("TC-GRPC-02 GetManga and SearchManga answer the backend", func(t *testing.T) {
		m, err := s.catalog.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: "one-piece"})
		if err != nil || m.Title != "One Piece" {
			t.Fatalf("get: %v %v", err, m)
		}
		r, err := s.catalog.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Query: "yazawa"})
		if err != nil || r.Total != 1 || r.Items[0].Id != "nana" {
			t.Fatalf("search: %v %v", err, r)
		}
	})
	t.Run("TC-GRPC-03 status codes: NotFound, InvalidArgument", func(t *testing.T) {
		if _, err := s.catalog.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: "nope"}); code(err) != codes.NotFound {
			t.Errorf("unknown manga: %v", err)
		}
		if _, err := s.catalog.Manga.GetManga(ctx, &pb.GetMangaRequest{}); code(err) != codes.InvalidArgument {
			t.Errorf("empty id: %v", err)
		}
		if _, err := s.catalog.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Limit: 1000}); code(err) != codes.InvalidArgument {
			t.Errorf("limit 1000: %v", err)
		}
	})
	t.Run("TC-GRPC-04 UpdateChapters needs a service token", func(t *testing.T) {
		req := &pb.UpdateChaptersRequest{MangaId: "one-piece", TotalChapters: 2000}
		if _, err := s.catalog.Manga.UpdateChapters(ctx, req); code(err) != codes.Unauthenticated {
			t.Errorf("no token: %v", err)
		}
		if _, err := s.catalog.Manga.UpdateChapters(grpcclient.WithToken(ctx, alice), req); code(err) != codes.PermissionDenied {
			t.Errorf("user token: %v", err)
		}
		svc, _ := s.tokens.Issue(0, "test", auth.RoleService)
		if _, err := s.catalog.Manga.UpdateChapters(grpcclient.WithToken(ctx, svc), &pb.UpdateChaptersRequest{MangaId: "one-piece", TotalChapters: 5}); code(err) != codes.InvalidArgument {
			t.Errorf("count going down: %v", err)
		}
	})
	t.Run("TC-GRPC-05 an HTTP search is served by the catalog process", func(t *testing.T) {
		var page pageResp
		if c := s.call(t, "GET", "/api/manga?q=piece", alice, nil, &page); c != http.StatusOK || page.Total != 1 || page.Items[0].ID != "one-piece" {
			t.Fatalf("search: %d %+v", c, page)
		}
		var m mangaResp
		if c := s.call(t, "GET", "/api/manga/death-note", alice, nil, &m); c != http.StatusOK || m.Author != "Ohba Tsugumi" || m.TotalChapters != 108 {
			t.Fatalf("details: %d %+v", c, m)
		}
	})
	t.Run("TC-GRPC-06 the admin release goes through UpdateChapters", func(t *testing.T) {
		var m mangaResp
		if c := s.call(t, "POST", "/api/admin/manga/one-piece/release", s.adminToken(t), nil, &m); c != http.StatusOK || m.TotalChapters != 1101 {
			t.Fatalf("release: %d %+v", c, m)
		}
		got, err := s.catalog.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: "one-piece"})
		if err != nil || got.TotalChapters != 1101 {
			t.Fatalf("catalog after release: %v %v", err, got)
		}
	})
	t.Run("TC-GRPC-07 a stopped catalog gives a bounded 503, a restarted one serves again", func(t *testing.T) {
		s.stopCatalog()
		start := time.Now()
		var e entryResp
		c := s.call(t, "GET", "/api/manga?q=piece", alice, nil, &e)
		took := time.Since(start)
		expectStatus(t, "search with the catalog stopped", c, http.StatusServiceUnavailable, e.Error)
		if took > catalogTimeout+2*time.Second {
			t.Errorf("503 came after %v; the deadline is %v", took, catalogTimeout)
		}
		s.startCatalog()
		waitFor(t, "catalog to come back", func() bool {
			var page pageResp
			return s.call(t, "GET", "/api/manga?q=piece", alice, nil, &page) == http.StatusOK && page.Total == 1
		})
	})
}
