package e2e

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/grpcclient"
)

func TestAcceptanceGRPC(t *testing.T) {
	s := startWith(t, catalog)
	alice := s.register(t, "alice")
	ctx := context.Background()
	aliceCtx := grpcclient.WithToken(ctx, alice)

	code := func(err error) codes.Code { return status.Code(err) }

	t.Run("TC-GRPC-01 health check reports SERVING", func(t *testing.T) {
		if err := s.core.Ping(ctx); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("TC-GRPC-02 GetManga and SearchManga need no token", func(t *testing.T) {
		m, err := s.core.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: "one-piece"})
		if err != nil || m.Title != "One Piece" {
			t.Fatalf("get: %v %v", err, m)
		}
		r, err := s.core.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Query: "yazawa"})
		if err != nil || r.Total != 1 || r.Items[0].Id != "nana" {
			t.Fatalf("search: %v %v", err, r)
		}
	})
	t.Run("TC-GRPC-03 status codes: NotFound, InvalidArgument", func(t *testing.T) {
		if _, err := s.core.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: "nope"}); code(err) != codes.NotFound {
			t.Errorf("unknown manga: %v", err)
		}
		if _, err := s.core.Manga.GetManga(ctx, &pb.GetMangaRequest{}); code(err) != codes.InvalidArgument {
			t.Errorf("empty id: %v", err)
		}
		if _, err := s.core.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Limit: 1000}); code(err) != codes.InvalidArgument {
			t.Errorf("limit 1000: %v", err)
		}
	})
	t.Run("TC-GRPC-04 library methods need a token (Unauthenticated)", func(t *testing.T) {
		if _, err := s.core.Library.GetLibrary(ctx, &pb.GetLibraryRequest{}); code(err) != codes.Unauthenticated {
			t.Errorf("no token: %v", err)
		}
		if _, err := s.core.Library.GetLibrary(grpcclient.WithToken(ctx, "garbage"), &pb.GetLibraryRequest{}); code(err) != codes.Unauthenticated {
			t.Errorf("bad token: %v", err)
		}
	})
	t.Run("TC-GRPC-05 an HTTP login token works over gRPC", func(t *testing.T) {
		e, err := s.core.Library.AddToLibrary(aliceCtx, &pb.AddToLibraryRequest{MangaId: "one-piece", Status: "reading"})
		if err != nil || e.MangaTitle != "One Piece" {
			t.Fatalf("add: %v %v", err, e)
		}
		if _, err := s.core.Library.AddToLibrary(aliceCtx, &pb.AddToLibraryRequest{MangaId: "one-piece"}); code(err) != codes.AlreadyExists {
			t.Errorf("duplicate: %v", err)
		}
	})
	t.Run("TC-GRPC-06 gRPC progress update is visible over HTTP", func(t *testing.T) {
		if _, err := s.core.Library.UpdateProgress(aliceCtx, &pb.UpdateProgressRequest{MangaId: "one-piece", CurrentChapter: ptr(int32(77))}); err != nil {
			t.Fatal(err)
		}
		var lib libResp
		s.call(t, "GET", "/users/library", alice, nil, &lib)
		if len(lib.Items) != 1 || lib.Items[0].CurrentChapter != 77 {
			t.Fatalf("library %+v", lib)
		}
		if _, err := s.core.Library.UpdateProgress(aliceCtx, &pb.UpdateProgressRequest{MangaId: "one-piece", CurrentChapter: ptr(int32(9999))}); code(err) != codes.InvalidArgument {
			t.Errorf("out of range: %v", err)
		}
	})
	t.Run("TC-GRPC-07 users cannot release chapters or open the event stream (PermissionDenied)", func(t *testing.T) {
		if _, err := s.core.Manga.ReleaseChapter(aliceCtx, &pb.ReleaseChapterRequest{MangaId: "one-piece"}); code(err) != codes.PermissionDenied {
			t.Errorf("release: %v", err)
		}
		cctx, cancel := context.WithTimeout(aliceCtx, 3*time.Second)
		defer cancel()
		stream, err := s.core.Events.Subscribe(cctx, &pb.SubscribeRequest{Subscriber: "alice"})
		if err == nil {
			_, err = stream.Recv()
		}
		if code(err) != codes.PermissionDenied {
			t.Errorf("subscribe: %v", err)
		}
	})
	t.Run("TC-GRPC-08 remove over gRPC", func(t *testing.T) {
		if _, err := s.core.Library.RemoveFromLibrary(aliceCtx, &pb.RemoveFromLibraryRequest{MangaId: "one-piece"}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.core.Library.RemoveFromLibrary(aliceCtx, &pb.RemoveFromLibraryRequest{MangaId: "one-piece"}); code(err) != codes.NotFound {
			t.Errorf("remove again: %v", err)
		}
	})
}
