export function mangaAPI(send) {
  return {
    // opts: { signal } to cancel the request (A-5)
    search: (filters, opts) => send("GET", "/manga?" + new URLSearchParams(filters), undefined, opts),
    get: (id, opts) => send("GET", "/manga/" + encodeURIComponent(id), undefined, opts),
    // C-37: titles sharing genres, without the member's library.
    related: (id, { limit = 6, offset = 0 } = {}, opts) =>
      send("GET", "/manga/" + encodeURIComponent(id) + "/related?" + new URLSearchParams({ limit, offset }), undefined, opts),
    release: (id) => send("POST", "/manga/" + encodeURIComponent(id) + "/release"),
  };
}
