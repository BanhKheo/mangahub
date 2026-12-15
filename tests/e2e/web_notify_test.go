package e2e

import (
	"net/http"
	"strings"
	"testing"

	gws "github.com/gorilla/websocket"

	"mangahub/pkg/models"
)

// TestAcceptanceWebNotify: the web app's bell (/ws/notify) hears about a
// released chapter of a title in the user's library, like UDP subscribers.
func TestAcceptanceWebNotify(t *testing.T) {
	s := start(t)
	token := s.register(t, "bellreader")
	if code := s.call(t, "POST", "/api/library", token, map[string]any{"manga_id": "one-piece", "status": "reading"}, nil); code != http.StatusCreated {
		t.Fatalf("add: %d", code)
	}

	conn, _, err := gws.DefaultDialer.Dial(strings.Replace(s.wsURL, "/ws", "/ws/notify", 1), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.WriteJSON(models.WebNotifyRequest{Type: models.WebNotifyAuth, Token: token})
	var ready models.Reply
	readWS(t, conn, &ready)
	if ready.Type != models.WebNotifyReady {
		t.Fatalf("want ready, got %+v", ready)
	}

	var released struct {
		TotalChapters int32 `json:"total_chapters"`
	}
	if code := s.call(t, "POST", "/api/admin/manga/one-piece/release", s.adminToken(t), nil, &released); code != http.StatusOK {
		t.Fatalf("release: %d", code)
	}
	var notice models.ReleaseNotice
	readWS(t, conn, &notice)
	if notice.Type != models.WebNotifyRelease || notice.MangaID != "one-piece" || notice.Chapter != released.TotalChapters {
		t.Fatalf("want a release notice for chapter %d, got %+v", released.TotalChapters, notice)
	}
}
