export function libraryAPI(send) {
  return {
    list: (status) => send("GET", "/users/library?status=" + encodeURIComponent(status)),
    add: (id, status) => send("POST", "/users/library", { manga_id: id, status }),
    remove: (id) => send("DELETE", "/users/library/" + encodeURIComponent(id)),
    update: (id, changes) => send("PUT", "/users/progress", { ...changes, manga_id: id }),
  };
}
