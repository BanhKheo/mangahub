export function readerAPI(send) {
  return {
    chapters: (mangaId, lang, offset = 0) =>
      send("GET", "/reader/manga/" + encodeURIComponent(mangaId) + "/chapters?" + new URLSearchParams({ lang, offset })),
    chapter: (chapterId) => send("GET", "/reader/chapters/" + encodeURIComponent(chapterId)),
  };
}

export function coverURL(mangaId) {
  return "/reader/manga/" + encodeURIComponent(mangaId) + "/cover";
}
