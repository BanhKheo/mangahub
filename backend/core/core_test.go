package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
	"mangahub/backend/catalog"
	"mangahub/pkg/grpcclient"
	"mangahub/pkg/models"
)

func i32(v int32) *int32 { return &v }

var testManga = []models.Manga{
	{ID: "one-piece", Title: "One Piece", Author: "Oda Eiichiro", Genres: []string{"Action", "Shounen"}, Status: "ongoing", TotalChapters: 1100},
	{ID: "death-note", Title: "Death Note", Author: "Ohba Tsugumi", Genres: []string{"Mystery", "Shounen"}, Status: "completed", TotalChapters: 108},
	{ID: "fruits-basket", Title: "Fruits Basket", Author: "Takaya Natsuki", Genres: []string{"Romance"}, Status: "completed", TotalChapters: 136},
}

type env struct {
	core        *Core
	tokens      *auth.TokenManager
	stopCatalog func()
}

// newEnv starts a Catalog Service on a real local port (so a test can stop
// it) and opens a backend core that reaches it over gRPC.
func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	data, _ := json.Marshal(testManga)
	if err := os.WriteFile(filepath.Join(dir, "manga.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokenManager("test-secret", time.Hour)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	cat, err := catalog.Open(filepath.Join(dir, "catalog.db"), tokens, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cat.Close() })
	if err := cat.Bootstrap(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { cat.Serve(ctx, lis); close(done) }()
	stop := func() { cancel(); <-done }
	t.Cleanup(stop)

	client, err := grpcclient.Dial(lis.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	c, err := Open(filepath.Join(dir, "backend.db"), client.Manga, time.Second, tokens, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if err := c.Bootstrap(context.Background(), "admin", "admin123"); err != nil {
		t.Fatal(err)
	}
	return &env{core: c, tokens: tokens, stopCatalog: stop}
}

// register creates a user and returns a context carrying their verified
// claims, as the HTTP middleware or the TCP auth step would build it.
func (e *env) register(t *testing.T, name string) (context.Context, Session) {
	t.Helper()
	s, err := e.core.Auth.Register(context.Background(), name, name+"@example.com", "secret123")
	if err != nil {
		t.Fatalf("register %s: %v", name, err)
	}
	claims, err := e.tokens.Verify(s.Token)
	if err != nil {
		t.Fatal(err)
	}
	return auth.WithClaims(context.Background(), claims), s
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
	if reg.User.Username != "alice" || reg.User.Role != auth.RoleUser || reg.User.ID == 0 || reg.User.CreatedAt == 0 {
		t.Fatalf("unexpected user %+v", reg.User)
	}

	_, err := e.core.Auth.Register(ctx, "ALICE", "", "secret123")
	wantCode(t, err, codes.AlreadyExists)
	_, err = e.core.Auth.Register(ctx, "bob", "", "weak")
	wantCode(t, err, codes.InvalidArgument)
	_, err = e.core.Auth.Register(ctx, "bob", "not-an-email", "secret123")
	wantCode(t, err, codes.InvalidArgument)

	login, err := e.core.Auth.Login(ctx, "alice", "secret123")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := e.tokens.Verify(login.Token)
	if err != nil || claims.UserID != reg.User.ID {
		t.Fatalf("bad token: %v %+v", err, claims)
	}
	// The reported expiry is the token's own exp claim.
	if login.ExpiresAt != claims.ExpiresAt.Unix() {
		t.Fatalf("expires_at %d, token exp %d", login.ExpiresAt, claims.ExpiresAt.Unix())
	}
	if _, err := e.core.Auth.Login(ctx, "alice@example.com", "secret123"); err != nil {
		t.Errorf("login by email: %v", err)
	}
	// A wrong password and an unknown user get the same answer.
	_, err = e.core.Auth.Login(ctx, "alice", "wrong-pass1")
	wantCode(t, err, codes.Unauthenticated)
	_, err = e.core.Auth.Login(ctx, "nobody", "secret123")
	wantCode(t, err, codes.Unauthenticated)

	// The password is stored as a bcrypt hash, never as given.
	var hash string
	e.core.db.QueryRow(`SELECT password_hash FROM users WHERE username = 'alice'`).Scan(&hash)
	if hash == "" || hash == "secret123" || !auth.CheckPassword(hash, "secret123") {
		t.Fatalf("stored password %q is not a hash of the password", hash)
	}
}

func TestRefreshIssuesNewToken(t *testing.T) {
	e := newEnv(t)
	ctx, reg := e.register(t, "dave")
	resp, err := e.core.Auth.Refresh(ctx)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := e.tokens.Verify(resp.Token)
	if err != nil || claims.UserID != reg.User.ID || resp.User.Username != "dave" {
		t.Fatalf("refresh gave %+v, %v", resp.User, err)
	}
	_, err = e.core.Auth.Refresh(context.Background())
	wantCode(t, err, codes.Unauthenticated)
}

func TestLibraryFlowAndVersion(t *testing.T) {
	e := newEnv(t)
	lib := e.core.Library
	ctx, _ := e.register(t, "alice")

	_, err := lib.GetLibrary(context.Background(), "")
	wantCode(t, err, codes.Unauthenticated)
	// A raw token in gRPC metadata is not an identity here: only claims the
	// edge verified and put into ctx count.
	_, err = lib.GetLibrary(grpcclient.WithToken(context.Background(), "garbage"), "")
	wantCode(t, err, codes.Unauthenticated)

	entry, err := lib.AddToLibrary(ctx, AddToLibraryRequest{MangaID: "one-piece"})
	if err != nil || entry.Status != models.StatusPlanToRead || entry.MangaTitle != "One Piece" || entry.TotalChapters != 1100 || entry.Version != 1 {
		t.Fatalf("add: %v %v", err, entry)
	}
	_, err = lib.AddToLibrary(ctx, AddToLibraryRequest{MangaID: "one-piece"})
	wantCode(t, err, codes.AlreadyExists)
	_, err = lib.AddToLibrary(ctx, AddToLibraryRequest{MangaID: "nope"})
	wantCode(t, err, codes.NotFound)
	_, err = lib.AddToLibrary(ctx, AddToLibraryRequest{MangaID: "death-note", Status: "bogus"})
	wantCode(t, err, codes.InvalidArgument)

	dn, err := lib.AddToLibrary(ctx, AddToLibraryRequest{MangaID: "death-note", Status: "completed", Rating: 9})
	if err != nil || dn.CurrentChapter != 108 || dn.Rating != 9 {
		t.Fatalf("add completed: %v %v", err, dn)
	}

	up, err := lib.UpdateProgress(ctx, UpdateProgressRequest{MangaID: "one-piece", CurrentChapter: i32(1095)})
	if err != nil || up.CurrentChapter != 1095 || up.Status != models.StatusReading || up.Version != 2 {
		t.Fatalf("update: %v %v", err, up)
	}
	// 0 <= chapter <= total_chapters
	_, err = lib.UpdateProgress(ctx, UpdateProgressRequest{MangaID: "one-piece", CurrentChapter: i32(1101)})
	wantCode(t, err, codes.InvalidArgument)
	_, err = lib.UpdateProgress(ctx, UpdateProgressRequest{MangaID: "one-piece", CurrentChapter: i32(-1)})
	wantCode(t, err, codes.InvalidArgument)
	if _, err := lib.UpdateProgress(ctx, UpdateProgressRequest{MangaID: "one-piece", CurrentChapter: i32(1100)}); err != nil {
		t.Fatalf("the last chapter is allowed: %v", err)
	}
	_, err = lib.UpdateProgress(ctx, UpdateProgressRequest{MangaID: "fruits-basket", CurrentChapter: i32(1)})
	wantCode(t, err, codes.NotFound)

	rated, err := lib.UpdateProgress(ctx, UpdateProgressRequest{MangaID: "one-piece", Rating: i32(10)})
	if err != nil || rated.CurrentChapter != 1100 || rated.Rating != 10 || rated.Version != 4 {
		t.Fatalf("rating: %v %v (rejected updates must not bump the version)", err, rated)
	}

	all, err := lib.GetLibrary(ctx, "")
	if err != nil || len(all) != 2 {
		t.Fatalf("library: %v %v", err, all)
	}

	// Another user's library is separate.
	bobCtx, _ := e.register(t, "bob")
	bobLib, _ := lib.GetLibrary(bobCtx, "")
	if len(bobLib) != 0 {
		t.Errorf("bob sees alice's entries: %v", bobLib)
	}
	_, err = lib.UpdateProgress(bobCtx, UpdateProgressRequest{MangaID: "one-piece", CurrentChapter: i32(1)})
	wantCode(t, err, codes.NotFound)

	if err := lib.RemoveFromLibrary(ctx, "death-note"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, lib.RemoveFromLibrary(ctx, "death-note"), codes.NotFound)
}

// The event of an update carries the TCP session that made it, so the TCP
// server can skip that session.
func TestUpdatePublishesEventWithOrigin(t *testing.T) {
	e := newEnv(t)
	ctx, alice := e.register(t, "alice")
	if _, err := e.core.Library.AddToLibrary(ctx, AddToLibraryRequest{MangaID: "one-piece"}); err != nil {
		t.Fatal(err)
	}
	_, events, cancel := e.core.Events.Subscribe(0)
	defer cancel()
	if _, err := e.core.Library.UpdateProgress(ctx, UpdateProgressRequest{
		MangaID: "one-piece", CurrentChapter: i32(7), Source: "http:tui", OriginSession: "sess_a",
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-events:
		p := ev.Progress
		if ev.Type != EventProgressUpdated || p == nil || p.UserID != alice.User.ID ||
			p.OriginSession != "sess_a" || p.Entry.CurrentChapter != 7 || p.Entry.Version != 2 {
			t.Fatalf("unexpected event %v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no event")
	}
}

func TestReleaseChapterUpdatesCatalogAndPublishes(t *testing.T) {
	e := newEnv(t)
	aliceCtx, alice := e.register(t, "alice")
	if _, err := e.core.Library.AddToLibrary(aliceCtx, AddToLibraryRequest{MangaID: "one-piece", Status: "reading"}); err != nil {
		t.Fatal(err)
	}
	_, events, cancel := e.core.Events.Subscribe(0)
	defer cancel()

	m, err := e.core.ReleaseChapter(context.Background(), "one-piece", "admin")
	if err != nil || m.TotalChapters != 1101 {
		t.Fatalf("release: %v %v", err, m)
	}
	select {
	case ev := <-events:
		c := ev.Chapter
		if ev.Type != EventChapterReleased || c == nil || c.Chapter != 1101 || len(c.UserIDs) != 1 || c.UserIDs[0] != alice.User.ID {
			t.Fatalf("unexpected event %v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("no event")
	}
	// The new chapter is allowed at once: the limit is read from the catalog.
	if _, err := e.core.Library.UpdateProgress(aliceCtx, UpdateProgressRequest{MangaID: "one-piece", CurrentChapter: i32(1101)}); err != nil {
		t.Fatal(err)
	}

	_, err = e.core.ReleaseChapter(context.Background(), "death-note", "admin")
	wantCode(t, err, codes.FailedPrecondition)
	_, err = e.core.ReleaseChapter(context.Background(), "nope", "admin")
	wantCode(t, err, codes.NotFound)
}

// With the catalog stopped, calls that need manga data fail with Unavailable
// within the deadline, and the library is still listed.
func TestCatalogDown(t *testing.T) {
	e := newEnv(t)
	ctx, _ := e.register(t, "alice")
	if _, err := e.core.Library.AddToLibrary(ctx, AddToLibraryRequest{MangaID: "one-piece"}); err != nil {
		t.Fatal(err)
	}
	e.stopCatalog()

	start := time.Now()
	_, err := e.core.Library.UpdateProgress(ctx, UpdateProgressRequest{MangaID: "one-piece", CurrentChapter: i32(5)})
	wantCode(t, err, codes.Unavailable)
	_, err = e.core.ReleaseChapter(context.Background(), "one-piece", "admin")
	wantCode(t, err, codes.Unavailable)
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("calls took %v; the 1s deadline should bound them", took)
	}

	lib, err := e.core.Library.GetLibrary(ctx, "")
	if err != nil || len(lib) != 1 || lib[0].MangaTitle != "one-piece" || lib[0].TotalChapters != 0 {
		t.Fatalf("library without catalog: %v %v", err, lib)
	}
	// The rejected update did not change anything.
	if lib[0].CurrentChapter != 0 || lib[0].Version != 1 {
		t.Fatalf("entry changed: %v", lib[0])
	}
	// Entries never asks the catalog, so it answers at once.
	start = time.Now()
	rows, err := e.core.Library.Entries(ctx)
	if err != nil || len(rows) != 1 || rows[0].MangaID != "one-piece" || rows[0].Version != 1 {
		t.Fatalf("entries without catalog: %v %v", err, rows)
	}
	if took := time.Since(start); took > 200*time.Millisecond {
		t.Fatalf("Entries took %v: it must not wait for the catalog", took)
	}
}

func TestReadingHistory(t *testing.T) {
	e := newEnv(t)
	ctx, _ := e.register(t, "erin")
	record := func(manga, chapter string) error {
		_, err := e.core.Library.RecordHistory(ctx, manga, chapter, "1")
		return err
	}
	list := func() []HistoryEntry {
		t.Helper()
		items, err := e.core.Library.GetHistory(ctx, 0)
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	for _, ch := range []string{"a", "b", "c", "a"} {
		if err := record("one-piece", ch); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, h := range list() {
		got = append(got, h.ChapterID)
	}
	if fmt.Sprint(got) != "[a c b]" {
		t.Fatalf("history %v, want [a c b]", got)
	}
	if list()[0].MangaTitle != "One Piece" {
		t.Fatalf("title not filled from the catalog: %v", list()[0])
	}
	wantCode(t, record("nope", "x"), codes.NotFound)
	wantCode(t, record("one-piece", "../etc"), codes.InvalidArgument)

	for i := range 55 {
		if err := record("death-note", fmt.Sprintf("ch-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if h := list(); len(h) != 50 || h[0].ChapterID != "ch-54" {
		t.Fatalf("kept %d, newest %q; want 50, ch-54", len(h), h[0].ChapterID)
	}
	if err := e.core.Library.ClearHistory(ctx); err != nil {
		t.Fatal(err)
	}
	if h := list(); len(h) != 0 {
		t.Fatalf("after clear: %v", h)
	}
}

func TestBrokerFollowReplaysAfterFallingBehind(t *testing.T) {
	b := NewBroker(slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer b.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan int64, 1000)
	block := make(chan struct{})
	go b.Follow(ctx, "test", func(e *Event) {
		<-block // the first event stalls the subscriber so it falls behind
		got <- e.Seq
	})
	for b.Subscribers() == 0 {
		time.Sleep(time.Millisecond)
	}
	for range subscriberBuffer + 10 {
		b.Publish(&Event{})
	}
	close(block)
	var last int64
	deadline := time.After(3 * time.Second)
	for last < int64(subscriberBuffer+10) {
		select {
		case s := <-got:
			if s != last+1 {
				t.Fatalf("got seq %d after %d: an event was lost or repeated", s, last)
			}
			last = s
		case <-deadline:
			t.Fatalf("stopped at seq %d", last)
		}
	}
}

// A TCP session keeps the claims it authenticated with; once the token's
// expiry passes, per-user calls are refused instead of trusting them forever.
func TestExpiredClaimsAreRefused(t *testing.T) {
	e := newEnv(t)
	_, s := e.register(t, "frank")
	expired := &auth.Claims{UserID: s.User.ID, Username: "frank", Role: auth.RoleUser,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Second))}}
	_, err := e.core.Library.GetLibrary(auth.WithClaims(context.Background(), expired), "")
	wantCode(t, err, codes.Unauthenticated)
	if !strings.Contains(status.Convert(err).Message(), "expired") {
		t.Fatalf("message %q should say the session expired", status.Convert(err).Message())
	}
}
