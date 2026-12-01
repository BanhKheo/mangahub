package library

import pb "mangahub/gen/mangahubpb"

func EntryFromProto(e *pb.LibraryEntry) Entry {
	return Entry{
		MangaID: e.GetMangaId(), MangaTitle: e.GetMangaTitle(), Status: e.GetStatus(), CurrentChapter: e.GetCurrentChapter(),
		TotalChapters: e.GetTotalChapters(), Rating: e.GetRating(), UpdatedAt: e.GetUpdatedAtUnix(),
	}
}
