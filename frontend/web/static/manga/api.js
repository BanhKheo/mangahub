export function mangaAPI(send) {
  return {
    search: (filters) => send("GET", "/manga?" + new URLSearchParams(filters)),
    get: (id) => send("GET", "/manga/" + encodeURIComponent(id)),
    release: (id) => send("POST", "/manga/" + encodeURIComponent(id) + "/release"),
  };
}
