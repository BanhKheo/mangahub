package manga

import pb "mangahub/gen/mangahubpb"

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
