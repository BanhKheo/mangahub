package tcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/grpc/status"

	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/grpcclient"
	"mangahub/pkg/models"
)

func (s *ProgressSyncServer) dispatch(ctx context.Context, c *client, line []byte, log *slog.Logger) {
	var req models.SyncRequest
	if err := json.Unmarshal(line, &req); err != nil {
		c.enqueue(mustJSON(models.Reply{Type: models.SyncError, Message: "invalid JSON"}))
		return
	}
	switch req.Type {
	case models.SyncPing:
		c.enqueue(mustJSON(models.Reply{Type: models.SyncPong}))
	case models.SyncStatus:
		s.mu.Lock()
		devices := s.devicesLocked(c)
		s.mu.Unlock()
		c.enqueue(mustJSON(models.SyncStatusReply{
			Type: models.SyncStatus, SessionID: c.sessionID, Device: c.device, Devices: devices,
			ConnectedAt: c.connectedAt.Unix(), Sent: c.sent.Load(), Received: c.received.Load(),
		}))
	case models.SyncProgress:
		s.updateProgress(ctx, c, req, log)
	default:
		c.enqueue(mustJSON(models.Reply{Type: models.SyncError, Message: fmt.Sprintf("unknown message type %q", req.Type)}))
	}
}

// updateProgress sends a device's progress to the core and answers the sender
// with "saved". The resulting event comes back through the event stream and
// reaches the user's other sessions.
func (s *ProgressSyncServer) updateProgress(ctx context.Context, c *client, req models.SyncRequest, log *slog.Logger) {
	if req.MangaID == "" || req.Chapter == nil {
		c.enqueue(mustJSON(models.Reply{Type: models.SyncError, Message: "progress needs manga_id and chapter"}))
		return
	}
	update := &pb.UpdateProgressRequest{MangaId: req.MangaID, CurrentChapter: req.Chapter, Source: "tcp:" + c.device, OriginSession: c.sessionID}
	if req.Status != "" {
		update.Status = &req.Status
	}
	callCtx, cancel := context.WithTimeout(grpcclient.WithToken(ctx, c.token), 5*time.Second)
	defer cancel()
	entry, err := s.core.Library.UpdateProgress(callCtx, update)
	if err != nil {
		log.Warn("progress update rejected", "manga_id", req.MangaID, "error", err)
		c.enqueue(mustJSON(models.Reply{Type: models.SyncError, Message: status.Convert(err).Message()}))
		return
	}
	c.enqueue(mustJSON(models.ProgressUpdate{
		Type:          models.SyncSaved,
		UserID:        c.userID,
		Username:      c.username,
		MangaID:       entry.GetMangaId(),
		MangaTitle:    entry.GetMangaTitle(),
		Chapter:       entry.GetCurrentChapter(),
		TotalChapters: entry.GetTotalChapters(),
		Status:        entry.GetStatus(),
		Source:        update.Source,
		Timestamp:     entry.GetUpdatedAtUnix(),
	}))
}

// onEvent turns core events into progress updates for Broadcast.
func (s *ProgressSyncServer) onEvent(ctx context.Context) func(*pb.Event) {
	return func(e *pb.Event) {
		p := e.GetProgress()
		if p == nil || p.GetEntry() == nil {
			return
		}
		update := models.ProgressUpdate{
			OriginSession: p.GetOriginSession(),
			Type:          models.SyncProgress,
			UserID:        p.GetUserId(),
			Username:      p.GetUsername(),
			MangaID:       p.GetEntry().GetMangaId(),
			MangaTitle:    p.GetEntry().GetMangaTitle(),
			Chapter:       p.GetEntry().GetCurrentChapter(),
			TotalChapters: p.GetEntry().GetTotalChapters(),
			Status:        p.GetEntry().GetStatus(),
			Source:        p.GetSource(),
			Timestamp:     e.GetAtUnix(),
		}
		select {
		case s.Broadcast <- update:
		case <-ctx.Done():
		}
	}
}

// broadcastLoop sends each update to every connection of its user, except
// the session that sent the change.
func (s *ProgressSyncServer) broadcastLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case u := <-s.Broadcast:
			data := mustJSON(u)
			s.mu.Lock()
			n := 0
			for _, c := range s.connections {
				if c.userID == u.UserID && c.sessionID != u.OriginSession {
					c.enqueue(data)
					n++
				}
			}
			s.mu.Unlock()
			s.log.Info("progress broadcast", "user", u.Username, "manga_id", u.MangaID, "chapter", u.Chapter,
				"source", u.Source, "devices", n)
		}
	}
}
