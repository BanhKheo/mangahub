package core

import (
	"context"
	"time"

	"mangahub/backend/internal/rpc"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/models"
)

// ReleaseChapter is the admin chapter release (F04): it reads the manga from
// the catalog, raises its chapter count by one with the UpdateChapters RPC,
// and publishes a CHAPTER_RELEASED event; the UDP server turns that into
// new_chapter datagrams for the subscribed TUI clients. by is the admin's
// username, for the log.
func (c *Core) ReleaseChapter(ctx context.Context, mangaID, by string) (*pb.Manga, error) {
	m, err := c.manga(ctx, mangaID)
	if err != nil {
		return nil, err
	}
	sctx, err := c.serviceContext(ctx)
	if err != nil {
		return nil, rpc.Internal(c.log, "issue service token", err)
	}
	sctx, cancel := context.WithTimeout(sctx, c.timeout)
	defer cancel()
	updated, err := c.catalog.UpdateChapters(sctx, &pb.UpdateChaptersRequest{
		MangaId: m.ID, TotalChapters: int32(m.TotalChapters) + 1,
	})
	if err != nil {
		return nil, catalogError(err)
	}
	followers, err := c.library.Followers(ctx, m.ID, models.StatusDropped)
	if err != nil {
		// The chapter is out; only the follower list for the event is missing.
		c.log.Error("find followers failed", "manga_id", m.ID, "error", err)
	}
	c.log.Info("chapter released", "manga_id", m.ID, "chapter", updated.GetTotalChapters(),
		"followers", len(followers), "by", by)
	c.Events.Publish(&pb.Event{
		Type:   pb.EventType_EVENT_TYPE_CHAPTER_RELEASED,
		AtUnix: time.Now().Unix(),
		Chapter: &pb.ChapterReleased{
			MangaId:    updated.GetId(),
			MangaTitle: updated.GetTitle(),
			Chapter:    updated.GetTotalChapters(),
			UserIds:    followers,
		},
	})
	return updated, nil
}
