package core

import (
	"mangahub/backend/internal/rpc"
	"mangahub/pkg/models"
)

// checkChapter enforces 0 <= chapter <= total_chapters (F03), as the spec
// says, also when the catalog lists 0 chapters: then only 0 is accepted
// until a chapter is released. The total is read from the catalog for every
// update, so a release raises the limit at once.
func checkChapter(chapter int32, m models.Manga) error {
	limit := int32(m.TotalChapters)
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
