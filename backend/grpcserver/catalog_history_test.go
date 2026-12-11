package grpcserver

import (
	"context"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"

	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/grpcclient"
)

func ids(items []*pb.Manga) []string {
	out := make([]string, 0, len(items))
	for _, m := range items {
		out = append(out, m.GetId())
	}
	return out
}

func wantIDs(t *testing.T, got []*pb.Manga, want ...string) {
	t.Helper()
	g := ids(got)
	if fmt.Sprint(g) != fmt.Sprint(want) {
		t.Fatalf("got %v, want %v", g, want)
	}
}

func TestSearchSortGenresAndLetter(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	search := func(req *pb.SearchMangaRequest) []*pb.Manga {
		t.Helper()
		resp, err := e.client.Manga.SearchManga(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetItems()
	}

	wantIDs(t, search(&pb.SearchMangaRequest{}), "death-note", "fruits-basket", "one-piece")
	wantIDs(t, search(&pb.SearchMangaRequest{Sort: "chapters"}), "one-piece", "fruits-basket", "death-note")
	// every genre must match, and genre joins genres
	wantIDs(t, search(&pb.SearchMangaRequest{Genres: []string{"shounen", "Mystery"}}), "death-note")
	wantIDs(t, search(&pb.SearchMangaRequest{Genre: "Shounen", Genres: []string{"Adventure"}}), "one-piece")
	wantIDs(t, search(&pb.SearchMangaRequest{StartsWith: "F"}), "fruits-basket")
	wantIDs(t, search(&pb.SearchMangaRequest{StartsWith: "#"}))

	for _, bad := range []*pb.SearchMangaRequest{{Sort: "rating"}, {StartsWith: "ab"}, {StartsWith: "1"}} {
		_, err := e.client.Manga.SearchManga(ctx, bad)
		wantCode(t, err, codes.InvalidArgument)
	}

	m, err := e.client.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: "one-piece"})
	if err != nil {
		t.Fatal(err)
	}
	if m.GetAddedAtUnix() == 0 || m.GetUpdatedAtUnix() != m.GetAddedAtUnix() {
		t.Fatalf("new title: added_at %d, updated_at %d", m.GetAddedAtUnix(), m.GetUpdatedAtUnix())
	}
}

func TestReleaseMovesTitleToRecentlyUpdated(t *testing.T) {
	e := newEnv(t)
	login, err := e.client.Auth.Login(context.Background(), &pb.LoginRequest{Username: "admin", Password: "admin123"})
	if err != nil {
		t.Fatal(err)
	}
	admin := grpcclient.WithToken(context.Background(), login.GetToken())
	// Seeds share one timestamp, so push the others back a little first.
	if _, err := e.svc.db.Exec(`UPDATE manga SET updated_at = updated_at - 10`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.client.Manga.ReleaseChapter(admin, &pb.ReleaseChapterRequest{MangaId: "one-piece"}); err != nil {
		t.Fatal(err)
	}
	resp, err := e.client.Manga.SearchManga(context.Background(), &pb.SearchMangaRequest{Sort: "updated", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	wantIDs(t, resp.GetItems(), "one-piece")
}

func TestRelatedLeavesOutLibrary(t *testing.T) {
	e := newEnv(t)
	resp, err := e.client.Manga.RelatedManga(context.Background(), &pb.RelatedMangaRequest{Id: "one-piece"})
	if err != nil {
		t.Fatal(err)
	}
	wantIDs(t, resp.GetItems(), "death-note") // shares Shounen; Fruits Basket shares nothing
	if resp.GetTotal() != 1 {
		t.Fatalf("total %d, want 1", resp.GetTotal())
	}

	ctx, _ := e.register(t, "carol")
	if _, err := e.client.Library.AddToLibrary(ctx, &pb.AddToLibraryRequest{MangaId: "death-note"}); err != nil {
		t.Fatal(err)
	}
	resp, err = e.client.Manga.RelatedManga(ctx, &pb.RelatedMangaRequest{Id: "one-piece"})
	if err != nil {
		t.Fatal(err)
	}
	wantIDs(t, resp.GetItems())

	_, err = e.client.Manga.RelatedManga(context.Background(), &pb.RelatedMangaRequest{Id: "nope"})
	wantCode(t, err, codes.NotFound)
}

func TestRefreshIssuesNewToken(t *testing.T) {
	e := newEnv(t)
	ctx, reg := e.register(t, "dave")
	resp, err := e.client.Auth.Refresh(ctx, &pb.RefreshRequest{})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := e.tokens.Verify(resp.GetToken())
	if err != nil || claims.UserID != reg.GetUser().GetId() || resp.GetUser().GetUsername() != "dave" {
		t.Fatalf("refresh gave %+v, %v", resp.GetUser(), err)
	}
	_, err = e.client.Auth.Refresh(context.Background(), &pb.RefreshRequest{})
	wantCode(t, err, codes.Unauthenticated)
}

func TestReadingHistory(t *testing.T) {
	e := newEnv(t)
	ctx, _ := e.register(t, "erin")
	record := func(manga, chapter string) error {
		_, err := e.client.Library.RecordHistory(ctx, &pb.RecordHistoryRequest{MangaId: manga, ChapterId: chapter, Chapter: "1"})
		return err
	}
	list := func() []string {
		t.Helper()
		resp, err := e.client.Library.GetHistory(ctx, &pb.GetHistoryRequest{})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, h := range resp.GetItems() {
			out = append(out, h.GetChapterId())
		}
		return out
	}

	for _, ch := range []string{"a", "b", "c"} {
		if err := record("one-piece", ch); err != nil {
			t.Fatal(err)
		}
	}
	if err := record("one-piece", "a"); err != nil { // opened again: back on top
		t.Fatal(err)
	}
	if got := fmt.Sprint(list()); got != "[a c b]" {
		t.Fatalf("history %s, want [a c b]", got)
	}

	wantCode(t, record("nope", "x"), codes.NotFound)
	wantCode(t, record("one-piece", "../etc"), codes.InvalidArgument)
	_, err := e.client.Library.GetHistory(context.Background(), &pb.GetHistoryRequest{})
	wantCode(t, err, codes.Unauthenticated)

	// other users do not see it
	other, _ := e.register(t, "frank")
	resp, err := e.client.Library.GetHistory(other, &pb.GetHistoryRequest{})
	if err != nil || len(resp.GetItems()) != 0 {
		t.Fatalf("frank sees %d entries, %v", len(resp.GetItems()), err)
	}

	for i := range 55 {
		if err := record("death-note", fmt.Sprintf("ch-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if got := list(); len(got) != 50 || got[0] != "ch-54" {
		t.Fatalf("kept %d, newest %q; want 50, ch-54", len(got), got[0])
	}

	if _, err := e.client.Library.ClearHistory(ctx, &pb.ClearHistoryRequest{}); err != nil {
		t.Fatal(err)
	}
	if got := list(); len(got) != 0 {
		t.Fatalf("after clear: %v", got)
	}
}
