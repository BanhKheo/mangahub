package manga

import (
	"mangahub/backend/core"
	"mangahub/backend/httpserver/library"
	pb "mangahub/gen/mangahubpb"
)

func toManga(m *pb.Manga) mangaJSON {
	genres := m.GetGenres()
	if genres == nil {
		genres = []string{}
	}
	return mangaJSON{
		ID: m.GetId(), Title: m.GetTitle(), Author: m.GetAuthor(), Genres: genres, Status: m.GetStatus(),
		TotalChapters: m.GetTotalChapters(), Description: m.GetDescription(), CoverURL: m.GetCoverUrl(),
		AddedAt: m.GetAddedAtUnix(), UpdatedAt: m.GetUpdatedAtUnix(),
	}
}

// myEntry is the caller's library entry for m. Library.Entries does not ask
// the catalog, so the title and chapter count come from m itself.
func myEntry(e core.LibraryEntry, m mangaJSON) *library.Entry {
	out := library.EntryFrom(e)
	out.MangaTitle, out.TotalChapters = m.Title, m.TotalChapters
	return &out
}
