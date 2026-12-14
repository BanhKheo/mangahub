// The member's library, kept in the page (A-2): a Map of manga id → entry,
// loaded once after login. Cards read it for the bookmark mark (C-10) and
// the chat room list for the member's titles, so neither makes a request.
//
// trackLibrary wraps the library API so every add, update and remove also
// updates the Map; callers do not have to remember.
const entries = new Map();
const listeners = new Set();
let loaded = false;

function changed() {
  for (const fn of listeners) fn();
}

export const libraryStore = {
  get: (id) => entries.get(id) || null,
  has: (id) => entries.has(id),
  all: () => [...entries.values()],
  isLoaded: () => loaded,
  // replace puts a full list from the server in the Map.
  replace(items) {
    entries.clear();
    for (const e of items) entries.set(e.manga_id, e);
    loaded = true;
    changed();
  },
  clear() {
    entries.clear();
    loaded = false;
    changed();
  },
  // subscribe runs fn after every change; it returns the unsubscribe.
  subscribe(fn) {
    listeners.add(fn);
    return () => listeners.delete(fn);
  },
};

export function trackLibrary(api) {
  return {
    ...api,
    async list(status) {
      const data = await api.list(status);
      if (!status) libraryStore.replace(data.items);
      return data;
    },
    async add(id, status) {
      const r = await api.add(id, status);
      // The title and chapter count arrive with the next full list.
      entries.set(id, { manga_id: id, current_chapter: 0, rating: 0, ...entries.get(id), status, updated_at: Date.now() / 1000 });
      changed();
      return r;
    },
    async update(id, changes) {
      const r = await api.update(id, changes);
      const old = entries.get(id);
      if (old) entries.set(id, { ...old, ...changes, updated_at: Date.now() / 1000 });
      changed();
      return r;
    },
    async remove(id) {
      const r = await api.remove(id);
      entries.delete(id);
      changed();
      return r;
    },
    // load fills the store once per session; later calls reuse it.
    load() {
      if (loaded) return Promise.resolve();
      return this.list("").then(() => {}, () => {});
    },
  };
}
