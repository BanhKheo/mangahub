const KEY = "mh_history";
const MAX = 50;

// Reading history (P-6): the last 50 chapters opened, newest first. Every
// reader keeps it in localStorage on this device; a member's history is
// also stored on the server (R-4), so it follows them to other devices.
// An entry: { mangaId, title, chapterId, chapter (label), at (ms) }.
export function readHistory() {
  try {
    const list = JSON.parse(localStorage.getItem(KEY) || "[]");
    return Array.isArray(list) ? list.filter((h) => h && h.mangaId && h.chapterId) : [];
  } catch { return []; }
}

// recordHistory puts a chapter at the top; opening it again moves it up.
export function recordHistory(entry) {
  const list = readHistory().filter((h) => h.chapterId !== entry.chapterId);
  list.unshift({ ...entry, at: Date.now() });
  write(list.slice(0, MAX));
}

export function clearHistory() {
  write([]);
}

function write(list) {
  try { localStorage.setItem(KEY, JSON.stringify(list)); } catch { /* storage blocked */ }
}

// fromServer turns a /users/history item into a local entry.
export function fromServer(item) {
  return { mangaId: item.manga_id, title: item.manga_title, chapterId: item.chapter_id, chapter: item.chapter, at: item.read_at * 1000 };
}

// mergeHistory joins the server's list and this device's list: one entry
// per chapter (the newer visit wins), newest first, at most 50.
export function mergeHistory(server, local) {
  const byChapter = new Map();
  for (const h of [...server, ...local]) {
    const seen = byChapter.get(h.chapterId);
    if (!seen || h.at > seen.at) byChapter.set(h.chapterId, h);
  }
  return [...byChapter.values()].sort((a, b) => b.at - a.at).slice(0, MAX);
}

// bindHistory adds the server to the local history for members. A failed
// server call never blocks reading: the local list still has the visit.
export function bindHistory({ api, session }) {
  return {
    record(entry) {
      recordHistory(entry);
      if (session.token) api.record(entry).catch(() => { /* kept on this device */ });
    },
    // list resolves to { items, synced }: synced is false for a guest, or
    // when the server could not be reached and only this device is shown.
    async list() {
      const local = readHistory();
      if (!session.token) return { items: local, synced: false };
      try {
        const data = await api.list();
        return { items: mergeHistory(data.items.map(fromServer), local), synced: true };
      } catch {
        return { items: local, synced: false };
      }
    },
    async clear() {
      if (session.token) await api.clear();
      clearHistory();
    },
  };
}
