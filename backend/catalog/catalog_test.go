package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"mangahub/backend/auth"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/grpcclient"
	"mangahub/pkg/models"
)

var testManga = []models.Manga{
	{ID: "one-piece", Title: "One Piece", Author: "Oda Eiichiro", Genres: []string{"Action", "Adventure", "Shounen"}, Status: "ongoing", TotalChapters: 1100},
	{ID: "death-note", Title: "Death Note", Author: "Ohba Tsugumi", Genres: []string{"Mystery", "Shounen"}, Status: "completed", TotalChapters: 108},
	{ID: "fruits-basket", Title: "Fruits Basket", Author: "Takaya Natsuki", Genres: []string{"Romance", "Shoujo"}, Status: "completed", TotalChapters: 136},
}

type env struct {
	svc    *Service
	client pb.MangaServiceClient
	tokens *auth.TokenManager
	dir    string
}

// newEnv starts a catalog on an in-memory connection with the test manga.
func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	data, _ := json.Marshal(testManga)
	if err := os.WriteFile(filepath.Join(dir, "manga.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokenManager("test-secret", time.Hour)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := Open(filepath.Join(dir, "catalog.db"), tokens, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Close() })
	if err := svc.Bootstrap(context.Background(), dir); err != nil {
		t.Fatal(err)
	}

	lis := bufconn.Listen(1 << 20)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { svc.Serve(ctx, lis); close(done) }()
	t.Cleanup(func() { cancel(); <-done })

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &env{svc: svc, client: pb.NewMangaServiceClient(conn), tokens: tokens, dir: dir}
}

func (e *env) token(t *testing.T, role string) context.Context {
	t.Helper()
	tok, err := e.tokens.Issue(0, "test", role)
	if err != nil {
		t.Fatal(err)
	}
	return grpcclient.WithToken(context.Background(), tok)
}

func wantCode(t *testing.T, err error, code codes.Code) {
	t.Helper()
	if status.Code(err) != code {
		t.Fatalf("got %v, want code %v", err, code)
	}
}

func wantIDs(t *testing.T, got []*pb.Manga, want ...string) {
	t.Helper()
	g := make([]string, 0, len(got))
	for _, m := range got {
		g = append(g, m.GetId())
	}
	if fmt.Sprint(g) != fmt.Sprint(want) {
		t.Fatalf("got %v, want %v", g, want)
	}
}

func TestSearchAndGet(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	all, err := e.client.SearchManga(ctx, &pb.SearchMangaRequest{})
	if err != nil || all.Total != 3 || len(all.Items) != 3 {
		t.Fatalf("search all: %v %v", err, all)
	}
	byTitle, _ := e.client.SearchManga(ctx, &pb.SearchMangaRequest{Query: "piece"})
	if byTitle.Total != 1 || byTitle.Items[0].Id != "one-piece" {
		t.Errorf("query: %v", byTitle)
	}
	byAuthor, _ := e.client.SearchManga(ctx, &pb.SearchMangaRequest{Query: "ohba"})
	if byAuthor.Total != 1 || byAuthor.Items[0].Id != "death-note" {
		t.Errorf("author: %v", byAuthor)
	}
	shounen, _ := e.client.SearchManga(ctx, &pb.SearchMangaRequest{Genre: "shounen", Status: "completed"})
	if shounen.Total != 1 || shounen.Items[0].Id != "death-note" {
		t.Errorf("genre+status: %v", shounen)
	}
	page, _ := e.client.SearchManga(ctx, &pb.SearchMangaRequest{Limit: 1, Offset: 1})
	if page.Total != 3 || len(page.Items) != 1 || page.Items[0].Id != "fruits-basket" {
		t.Errorf("pagination: %v", page)
	}
	none, _ := e.client.SearchManga(ctx, &pb.SearchMangaRequest{Query: "100%_"})
	if none.Total != 0 {
		t.Errorf("LIKE wildcards not escaped: %v", none)
	}
	_, err = e.client.SearchManga(ctx, &pb.SearchMangaRequest{Status: "bogus"})
	wantCode(t, err, codes.InvalidArgument)

	m, err := e.client.GetManga(ctx, &pb.GetMangaRequest{Id: "one-piece"})
	if err != nil || m.Title != "One Piece" || m.TotalChapters != 1100 || len(m.Genres) != 3 {
		t.Fatalf("get: %v %v", err, m)
	}
	if m.GetAddedAtUnix() == 0 || m.GetUpdatedAtUnix() != m.GetAddedAtUnix() {
		t.Fatalf("new title: added_at %d, updated_at %d", m.GetAddedAtUnix(), m.GetUpdatedAtUnix())
	}
	_, err = e.client.GetManga(ctx, &pb.GetMangaRequest{Id: "nope"})
	wantCode(t, err, codes.NotFound)
}

func TestSearchSortGenresAndLetter(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	search := func(req *pb.SearchMangaRequest) []*pb.Manga {
		t.Helper()
		resp, err := e.client.SearchManga(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetItems()
	}
	wantIDs(t, search(&pb.SearchMangaRequest{}), "death-note", "fruits-basket", "one-piece")
	wantIDs(t, search(&pb.SearchMangaRequest{Sort: "chapters"}), "one-piece", "fruits-basket", "death-note")
	wantIDs(t, search(&pb.SearchMangaRequest{Genres: []string{"shounen", "Mystery"}}), "death-note")
	wantIDs(t, search(&pb.SearchMangaRequest{Genre: "Shounen", Genres: []string{"Adventure"}}), "one-piece")
	wantIDs(t, search(&pb.SearchMangaRequest{StartsWith: "F"}), "fruits-basket")
	wantIDs(t, search(&pb.SearchMangaRequest{StartsWith: "#"}))
	for _, bad := range []*pb.SearchMangaRequest{{Sort: "rating"}, {StartsWith: "ab"}, {StartsWith: "1"}} {
		_, err := e.client.SearchManga(ctx, bad)
		wantCode(t, err, codes.InvalidArgument)
	}
}

func TestUpdateChapters(t *testing.T) {
	e := newEnv(t)
	req := &pb.UpdateChaptersRequest{MangaId: "one-piece", TotalChapters: 1101}

	// A changing call needs a service (or admin) token.
	_, err := e.client.UpdateChapters(context.Background(), req)
	wantCode(t, err, codes.Unauthenticated)
	_, err = e.client.UpdateChapters(grpcclient.WithToken(context.Background(), "garbage"), req)
	wantCode(t, err, codes.Unauthenticated)
	_, err = e.client.UpdateChapters(e.token(t, auth.RoleUser), req)
	wantCode(t, err, codes.PermissionDenied)

	svc := e.token(t, auth.RoleService)
	// Seeds share one timestamp, so push the others back a little first.
	if _, err := e.svc.store.db.Exec(`UPDATE manga SET updated_at = updated_at - 10`); err != nil {
		t.Fatal(err)
	}
	m, err := e.client.UpdateChapters(svc, req)
	if err != nil || m.TotalChapters != 1101 {
		t.Fatalf("update: %v %v", err, m)
	}
	got, _ := e.client.GetManga(context.Background(), &pb.GetMangaRequest{Id: "one-piece"})
	if got.TotalChapters != 1101 {
		t.Fatalf("stored total %d, want 1101", got.TotalChapters)
	}
	recent, _ := e.client.SearchManga(context.Background(), &pb.SearchMangaRequest{Sort: "updated", Limit: 1})
	wantIDs(t, recent.GetItems(), "one-piece")

	_, err = e.client.UpdateChapters(svc, &pb.UpdateChaptersRequest{MangaId: "one-piece", TotalChapters: 1000})
	wantCode(t, err, codes.InvalidArgument) // cannot go down
	_, err = e.client.UpdateChapters(svc, &pb.UpdateChaptersRequest{MangaId: "death-note", TotalChapters: 109})
	wantCode(t, err, codes.FailedPrecondition) // finished series
	_, err = e.client.UpdateChapters(svc, &pb.UpdateChaptersRequest{MangaId: "nope", TotalChapters: 1})
	wantCode(t, err, codes.NotFound)
	_, err = e.client.UpdateChapters(svc, &pb.UpdateChaptersRequest{TotalChapters: 1})
	wantCode(t, err, codes.InvalidArgument)
}

func TestRelatedLeavesOutExcludedIDs(t *testing.T) {
	e := newEnv(t)
	resp, err := e.client.RelatedManga(context.Background(), &pb.RelatedMangaRequest{Id: "one-piece"})
	if err != nil {
		t.Fatal(err)
	}
	wantIDs(t, resp.GetItems(), "death-note") // shares Shounen; Fruits Basket shares nothing
	if resp.GetTotal() != 1 {
		t.Fatalf("total %d, want 1", resp.GetTotal())
	}
	resp, err = e.client.RelatedManga(context.Background(), &pb.RelatedMangaRequest{Id: "one-piece", ExcludeIds: []string{"death-note"}})
	if err != nil {
		t.Fatal(err)
	}
	wantIDs(t, resp.GetItems())
	_, err = e.client.RelatedManga(context.Background(), &pb.RelatedMangaRequest{Id: "nope"})
	wantCode(t, err, codes.NotFound)
}

// The seed is imported into an empty catalog only, so a chapter update
// survives a restart even though the seed file still has the old count.
func TestSeedOnlyWhenEmpty(t *testing.T) {
	e := newEnv(t)
	if _, err := e.client.UpdateChapters(e.token(t, auth.RoleService), &pb.UpdateChaptersRequest{MangaId: "one-piece", TotalChapters: 1105}); err != nil {
		t.Fatal(err)
	}
	more := append(testManga, models.Manga{ID: "nana", Title: "NANA", Status: "hiatus", TotalChapters: 84})
	data, _ := json.Marshal(more)
	if err := os.WriteFile(filepath.Join(e.dir, "manga.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Bootstrap(context.Background(), e.dir); err != nil {
		t.Fatal(err)
	}
	n, _ := e.svc.store.Count(context.Background())
	m, _ := e.svc.store.Get(context.Background(), "one-piece")
	if n != 3 || m.TotalChapters != 1105 {
		t.Fatalf("after second bootstrap: %d manga, one-piece has %d chapters; want 3 and 1105", n, m.TotalChapters)
	}
}
