package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/httpserver/websocket"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/models"
)

func (s *APIServer) chatHandler() *websocket.Handler {
	return &websocket.Handler{Hub: s.hub, Tokens: s.tokens, CheckRoom: s.checkRoom, Log: s.log}
}

// GET /chat/history?room=general
func (s *APIServer) chatHistory(c *gin.Context) {
	room := strings.ToLower(c.DefaultQuery("room", models.GeneralRoom))
	c.JSON(http.StatusOK, gin.H{"room": room, "messages": s.hub.History(room)})
}

// onEvent announces chapter releases in the chat (in the manga's room and
// in the general room) and sends a release notice to the followers' open
// notification sockets (F-5).
func (s *APIServer) onEvent(e *pb.Event) {
	ch := e.GetChapter()
	if e.GetType() != pb.EventType_EVENT_TYPE_CHAPTER_RELEASED || ch == nil {
		return
	}
	text := fmt.Sprintf("New chapter: %s chapter %d is out!", ch.GetMangaTitle(), ch.GetChapter())
	s.hub.Announce(ch.GetMangaId(), text)
	s.hub.Announce(models.GeneralRoom, text)
	s.notifier.Notify(ch.GetUserIds(), models.ReleaseNotice{
		Type: models.WebNotifyRelease, MangaID: ch.GetMangaId(), MangaTitle: ch.GetMangaTitle(),
		Chapter: ch.GetChapter(), Timestamp: e.GetAtUnix(),
	})
}

// checkRoom allows a chat room per manga id.
func (s *APIServer) checkRoom(ctx context.Context, room string) error {
	ctx, cancel := context.WithTimeout(ctx, s.core.CatalogTimeout())
	defer cancel()
	_, err := s.core.Catalog().GetManga(ctx, &pb.GetMangaRequest{Id: room})
	if status.Code(err) == codes.NotFound {
		return fmt.Errorf("no manga %q: rooms are \"general\" or a manga id", room)
	}
	if err != nil {
		return errors.New("cannot check the room right now, try again")
	}
	return nil
}
