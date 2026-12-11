// The language each title was first published in, as the chapter list
// reports it (R-1). Kept for the page's life: it does not change.
const originalLanguages = new Map();

export function readerAPI(send) {
  return {
    chapters: async (mangaId, lang, offset = 0, opts) => {
      const data = await send("GET", "/reader/manga/" + encodeURIComponent(mangaId) + "/chapters?" + new URLSearchParams({ lang, offset }), undefined, opts);
      if (data?.original_language) originalLanguages.set(mangaId, data.original_language);
      return data;
    },
    chapter: (chapterId) => send("GET", "/reader/chapters/" + encodeURIComponent(chapterId)),
  };
}

// originalLanguage is "ja", "ko", ... once a chapter list of the title has
// loaded, else "".
export function originalLanguage(mangaId) {
  return originalLanguages.get(mangaId) || "";
}

export function coverURL(mangaId) {
  return "/reader/manga/" + encodeURIComponent(mangaId) + "/cover";
}
