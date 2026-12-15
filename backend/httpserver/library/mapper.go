package library

import pb "mangahub/gen/mangahubpb"

func EntryFromProto(e *pb.LibraryEntry) Entry {
	return Entry{
		MangaID: e.GetMangaId(), MangaTitle: e.GetMangaTitle(), Status: e.GetStatus(), CurrentChapter: e.GetCurrentChapter(),
		TotalChapters: e.GetTotalChapters(), Rating: e.GetRating(), UpdatedAt: e.GetUpdatedAtUnix(),
		Version: e.GetVersion(),
	}
}

func historyFromProto(e *pb.HistoryEntry) HistoryEntry {
	return HistoryEntry{
		MangaID: e.GetMangaId(), MangaTitle: e.GetMangaTitle(), CoverURL: e.GetCoverUrl(),
		ChapterID: e.GetChapterId(), Chapter: e.GetChapter(), ReadAt: e.GetReadAtUnix(),
	}
}
