package core

import (
	"mangahub/backend/internal/rpc"
	"mangahub/pkg/models"
)

// Upper bound for chapters of a manga whose chapter count is unknown (0).
const maxUnknownChapters = 100000

// checkChapter enforces 0 <= chapter <= total_chapters (F03). The total is
// read from the catalog for every update, so a chapter release raises the
// limit at once.
func checkChapter(chapter int32, m models.Manga) error {
	limit := int32(m.TotalChapters)
	if limit == 0 {
		limit = maxUnknownChapters
	}
	if chapter < 0 || chapter > limit {
		return rpc.Invalid("chapter %d is out of range for %s, valid range: 0-%d", chapter, m.Title, limit)
	}
	return nil
}

func checkRating(r int32) error {
	if r < 0 || r > 10 {
		return rpc.Invalid("rating must be 1-10 (0 = no rating)")
	}
	return nil
}
