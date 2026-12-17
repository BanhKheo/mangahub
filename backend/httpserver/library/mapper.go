package library

import "mangahub/backend/core"

// EntryFrom is the JSON form of a library entry.
func EntryFrom(e core.LibraryEntry) Entry {
	return Entry{
		MangaID: e.MangaID, MangaTitle: e.MangaTitle, Status: e.Status, CurrentChapter: e.CurrentChapter,
		TotalChapters: e.TotalChapters, Rating: e.Rating, UpdatedAt: e.UpdatedAt, Version: e.Version,
	}
}

func historyFrom(e core.HistoryEntry) HistoryEntry {
	return HistoryEntry{
		MangaID: e.MangaID, MangaTitle: e.MangaTitle, CoverURL: e.CoverURL,
		ChapterID: e.ChapterID, Chapter: e.Chapter, ReadAt: e.ReadAt,
	}
}
