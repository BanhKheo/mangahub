package core

import (
	"context"
	"encoding/json"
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
	"google.golang.org/protobuf/proto"

	pb "mangahub/gen/mangahubpb"
	"mangahub/internal/auth"
	"mangahub/internal/coreclient"
	"mangahub/pkg/database"
	"mangahub/pkg/models"
)

var testManga = []models.Manga{
	{ID: "one-piece", Title: "One Piece", Author: "Oda Eiichiro", Genres: []string{"Action", "Adventure", "Shounen"}, Status: "ongoing", TotalChapters: 1100},
	{ID: "death-note", Title: "Death Note", Author: "Ohba Tsugumi", Genres: []string{"Mystery", "Shounen"}, Status: "completed", TotalChapters: 108},
	{ID: "fruits-basket", Title: "Fruits Basket", Author: "Takaya Natsuki", Genres: []string{"Romance", "Shoujo"}, Status: "completed", TotalChapters: 136},
}

type env struct {
	svc    *Service
	client *coreclient.Client
	tokens *auth.TokenManager
}

// newEnv starts a core on an in-memory connection with the test manga and
// an admin account (admin / admin123).
func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	data, _ := json.Marshal(testManga)
	if err := os.WriteFile(filepath.Join(dir, "manga.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	tokens := auth.NewTokenManager("test-secret", time.Hour)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := New(db, tokens, log)
	if err := svc.Bootstrap(context.Background(), dir, "admin", "admin123"); err != nil {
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
	return &env{
		svc:    svc,
		tokens: tokens,
		client: &coreclient.Client{
			Auth:    pb.NewAuthServiceClient(conn),
			Manga:   pb.NewMangaServiceClient(conn),
			Library: pb.NewLibraryServiceClient(conn),
			Events:  pb.NewEventServiceClient(conn),
		},
	}
}

func (e *env) register(t *testing.T, name string) (context.Context, *pb.AuthResponse) {
	t.Helper()
	resp, err := e.client.Auth.Register(context.Background(), &pb.RegisterRequest{Username: name, Password: "secret123", Email: name + "@example.com"})
	if err != nil {
		t.Fatalf("register %s: %v", name, err)
	}
	return coreclient.WithToken(context.Background(), resp.Token), resp
}

func wantCode(t *testing.T, err error, code codes.Code) {
	t.Helper()
	if status.Code(err) != code {
		t.Fatalf("got %v, want code %v", err, code)
	}
}

func TestRegisterAndLogin(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, reg := e.register(t, "alice")
	if reg.User.Username != "alice" || reg.User.Role != auth.RoleUser || reg.User.Id == 0 || reg.User.CreatedAtUnix == 0 {
		t.Fatalf("unexpected user %+v", reg.User)
	}

	_, err := e.client.Auth.Register(ctx, &pb.RegisterRequest{Username: "ALICE", Password: "secret123"})
	wantCode(t, err, codes.AlreadyExists)
	_, err = e.client.Auth.Register(ctx, &pb.RegisterRequest{Username: "bob", Password: "weak"})
	wantCode(t, err, codes.InvalidArgument)
	_, err = e.client.Auth.Register(ctx, &pb.RegisterRequest{Username: "bob", Password: "secret123", Email: "not-an-email"})
	wantCode(t, err, codes.InvalidArgument)

	login, err := e.client.Auth.Login(ctx, &pb.LoginRequest{Username: "alice", Password: "secret123"})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := e.tokens.Verify(login.Token)
	if err != nil || claims.UserID != reg.User.Id {
		t.Fatalf("bad token: %v %+v", err, claims)
	}
	if _, err := e.client.Auth.Login(ctx, &pb.LoginRequest{Username: "alice@example.com", Password: "secret123"}); err != nil {
		t.Errorf("login by email: %v", err)
	}
	_, err = e.client.Auth.Login(ctx, &pb.LoginRequest{Username: "alice", Password: "wrong-pass1"})
	wantCode(t, err, codes.Unauthenticated)
	_, err = e.client.Auth.Login(ctx, &pb.LoginRequest{Username: "nobody", Password: "secret123"})
	wantCode(t, err, codes.NotFound)
}

func TestSearchAndGet(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	all, err := e.client.Manga.SearchManga(ctx, &pb.SearchMangaRequest{})
	if err != nil || all.Total != 3 || len(all.Items) != 3 {
		t.Fatalf("search all: %v %v", err, all)
	}
	byTitle, _ := e.client.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Query: "piece"})
	if byTitle.Total != 1 || byTitle.Items[0].Id != "one-piece" {
		t.Errorf("query: %v", byTitle)
	}
	byAuthor, _ := e.client.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Query: "ohba"})
	if byAuthor.Total != 1 || byAuthor.Items[0].Id != "death-note" {
		t.Errorf("author: %v", byAuthor)
	}
	shounen, _ := e.client.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Genre: "shounen", Status: "completed"})
	if shounen.Total != 1 || shounen.Items[0].Id != "death-note" {
		t.Errorf("genre+status: %v", shounen)
	}
	page, _ := e.client.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Limit: 1, Offset: 1})
	if page.Total != 3 || len(page.Items) != 1 || page.Items[0].Id != "fruits-basket" {
		t.Errorf("pagination: %v", page)
	}
	none, _ := e.client.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Query: "100%_"})
	if none.Total != 0 {
		t.Errorf("LIKE wildcards not escaped: %v", none)
	}
	_, err = e.client.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Status: "bogus"})
	wantCode(t, err, codes.InvalidArgument)

	m, err := e.client.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: "one-piece"})
	if err != nil || m.Title != "One Piece" || m.TotalChapters != 1100 || len(m.Genres) != 3 {
		t.Fatalf("get: %v %v", err, m)
	}
	_, err = e.client.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: "nope"})
	wantCode(t, err, codes.NotFound)
}

func TestLibraryFlow(t *testing.T) {
	e := newEnv(t)
	ctx, _ := e.register(t, "alice")

	_, err := e.client.Library.GetLibrary(context.Background(), &pb.GetLibraryRequest{})
	wantCode(t, err, codes.Unauthenticated)
	_, err = e.client.Library.GetLibrary(coreclient.WithToken(context.Background(), "garbage"), &pb.GetLibraryRequest{})
	wantCode(t, err, codes.Unauthenticated)

	entry, err := e.client.Library.AddToLibrary(ctx, &pb.AddToLibraryRequest{MangaId: "one-piece"})
	if err != nil || entry.Status != models.StatusPlanToRead || entry.MangaTitle != "One Piece" || entry.TotalChapters != 1100 {
		t.Fatalf("add: %v %v", err, entry)
	}
	_, err = e.client.Library.AddToLibrary(ctx, &pb.AddToLibraryRequest{MangaId: "one-piece"})
	wantCode(t, err, codes.AlreadyExists)
	_, err = e.client.Library.AddToLibrary(ctx, &pb.AddToLibraryRequest{MangaId: "nope"})
	wantCode(t, err, codes.NotFound)
	_, err = e.client.Library.AddToLibrary(ctx, &pb.AddToLibraryRequest{MangaId: "death-note", Status: "bogus"})
	wantCode(t, err, codes.InvalidArgument)

	// Completing a finished series fills in the last chapter.
	dn, err := e.client.Library.AddToLibrary(ctx, &pb.AddToLibraryRequest{MangaId: "death-note", Status: "completed", Rating: 9})
	if err != nil || dn.CurrentChapter != 108 || dn.Rating != 9 {
		t.Fatalf("add completed: %v %v", err, dn)
	}

	// Reading a chapter of a planned manga moves it to reading.
	up, err := e.client.Library.UpdateProgress(ctx, &pb.UpdateProgressRequest{MangaId: "one-piece", CurrentChapter: proto.Int32(1095), Source: "test"})
	if err != nil || up.CurrentChapter != 1095 || up.Status != models.StatusReading {
		t.Fatalf("update: %v %v", err, up)
	}
	_, err = e.client.Library.UpdateProgress(ctx, &pb.UpdateProgressRequest{MangaId: "one-piece", CurrentChapter: proto.Int32(2000)})
	wantCode(t, err, codes.InvalidArgument)
	_, err = e.client.Library.UpdateProgress(ctx, &pb.UpdateProgressRequest{MangaId: "one-piece", Rating: proto.Int32(11)})
	wantCode(t, err, codes.InvalidArgument)
	_, err = e.client.Library.UpdateProgress(ctx, &pb.UpdateProgressRequest{MangaId: "fruits-basket", CurrentChapter: proto.Int32(1)})
	wantCode(t, err, codes.NotFound)

	// Only the rating changes; the rest is kept.
	rated, err := e.client.Library.UpdateProgress(ctx, &pb.UpdateProgressRequest{MangaId: "one-piece", Rating: proto.Int32(10)})
	if err != nil || rated.CurrentChapter != 1095 || rated.Rating != 10 || rated.Status != models.StatusReading {
		t.Fatalf("rating: %v %v", err, rated)
	}

	lib, err := e.client.Library.GetLibrary(ctx, &pb.GetLibraryRequest{})
	if err != nil || len(lib.Items) != 2 {
		t.Fatalf("library: %v %v", err, lib)
	}
	reading, _ := e.client.Library.GetLibrary(ctx, &pb.GetLibraryRequest{Status: "Reading"})
	if len(reading.Items) != 1 || reading.Items[0].MangaId != "one-piece" || reading.Items[0].UpdatedAtUnix == 0 {
		t.Errorf("reading filter: %v", reading)
	}

	// Another user's library is separate.
	bobCtx, _ := e.register(t, "bob")
	bobLib, _ := e.client.Library.GetLibrary(bobCtx, &pb.GetLibraryRequest{})
	if len(bobLib.Items) != 0 {
		t.Errorf("bob sees alice's entries: %v", bobLib)
	}

	if _, err := e.client.Library.RemoveFromLibrary(ctx, &pb.RemoveFromLibraryRequest{MangaId: "death-note"}); err != nil {
		t.Fatal(err)
	}
	_, err = e.client.Library.RemoveFromLibrary(ctx, &pb.RemoveFromLibraryRequest{MangaId: "death-note"})
	wantCode(t, err, codes.NotFound)
}

func TestReleaseChapterNeedsAdminAndPublishes(t *testing.T) {
	e := newEnv(t)
	aliceCtx, alice := e.register(t, "alice")
	if _, err := e.client.Library.AddToLibrary(aliceCtx, &pb.AddToLibraryRequest{MangaId: "one-piece", Status: "reading"}); err != nil {
		t.Fatal(err)
	}

	_, err := e.client.Manga.ReleaseChapter(aliceCtx, &pb.ReleaseChapterRequest{MangaId: "one-piece"})
	wantCode(t, err, codes.PermissionDenied)

	admin, err := e.client.Auth.Login(context.Background(), &pb.LoginRequest{Username: "admin", Password: "admin123"})
	if err != nil || admin.User.Role != auth.RoleAdmin {
		t.Fatalf("admin login: %v %v", err, admin)
	}
	adminCtx := coreclient.WithToken(context.Background(), admin.Token)

	backlog, events, cancel := e.svc.Events().Subscribe(0)
	defer cancel()
	if len(backlog) != 0 {
		t.Fatalf("fresh subscriber got a backlog: %v", backlog)
	}

	m, err := e.client.Manga.ReleaseChapter(adminCtx, &pb.ReleaseChapterRequest{MangaId: "one-piece"})
	if err != nil || m.TotalChapters != 1101 {
		t.Fatalf("release: %v %v", err, m)
	}
	select {
	case ev := <-events:
		c := ev.GetChapter()
		if ev.Type != pb.EventType_EVENT_TYPE_CHAPTER_RELEASED || c.Chapter != 1101 || len(c.UserIds) != 1 || c.UserIds[0] != alice.User.Id {
			t.Fatalf("unexpected event %v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no event")
	}

	_, err = e.client.Manga.ReleaseChapter(adminCtx, &pb.ReleaseChapterRequest{MangaId: "death-note"})
	wantCode(t, err, codes.FailedPrecondition)
}

func TestSubscribeStreamReplaysMissedEvents(t *testing.T) {
	e := newEnv(t)
	aliceCtx, _ := e.register(t, "alice")
	if _, err := e.client.Library.AddToLibrary(aliceCtx, &pb.AddToLibraryRequest{MangaId: "one-piece"}); err != nil {
		t.Fatal(err)
	}

	// Users cannot open the internal stream.
	stream, err := e.client.Events.Subscribe(aliceCtx, &pb.SubscribeRequest{Subscriber: "alice"})
	if err == nil {
		_, err = stream.Recv()
	}
	wantCode(t, err, codes.PermissionDenied)

	for ch := int32(1); ch <= 3; ch++ {
		if _, err := e.client.Library.UpdateProgress(aliceCtx, &pb.UpdateProgressRequest{MangaId: "one-piece", CurrentChapter: proto.Int32(ch)}); err != nil {
			t.Fatal(err)
		}
	}

	// Events 1-4 exist (one add, three updates); a subscriber that saw 2 gets 3 and 4.
	svcToken, _ := e.tokens.Issue(0, "tcp-test", auth.RoleService)
	ctx, cancel := context.WithTimeout(coreclient.WithToken(context.Background(), svcToken), 5*time.Second)
	defer cancel()
	stream, err = e.client.Events.Subscribe(ctx, &pb.SubscribeRequest{Subscriber: "tcp-test", AfterSeq: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []int32{2, 3} {
		ev, err := stream.Recv()
		if err != nil {
			t.Fatal(err)
		}
		if ev.Type != pb.EventType_EVENT_TYPE_PROGRESS_UPDATED || ev.GetProgress().GetEntry().GetCurrentChapter() != want {
			t.Fatalf("replay: got %v, want chapter %d", ev, want)
		}
	}

	// A live event follows the replay.
	if _, err := e.client.Library.UpdateProgress(aliceCtx, &pb.UpdateProgressRequest{MangaId: "one-piece", CurrentChapter: proto.Int32(10), Source: "tcp:phone"}); err != nil {
		t.Fatal(err)
	}
	ev, err := stream.Recv()
	if err != nil || ev.Seq != 5 || ev.GetProgress().GetSource() != "tcp:phone" || ev.GetProgress().GetUsername() != "alice" {
		t.Fatalf("live event: %v %v", err, ev)
	}
}
