export function historyAPI(send) {
  return {
    list: () => send("GET", "/users/history"),
    record: (e) => send("POST", "/users/history", { manga_id: e.mangaId, chapter_id: e.chapterId, chapter: e.chapter }),
    clear: () => send("DELETE", "/users/history"),
  };
}
