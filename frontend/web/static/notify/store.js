const KEY = "mh_notices";
const MAX = 30;

// The member's release notices (F-5), newest first, kept in localStorage
// so they survive a reload. They belong to one user: another account on
// the same browser starts empty.
// A notice: { key, mangaId, title, chapter, at (ms), read }.
export function readNotices(user) {
  try {
    const saved = JSON.parse(localStorage.getItem(KEY) || "null");
    return saved && saved.user === user && Array.isArray(saved.items) ? saved.items : [];
  } catch { return []; }
}

export function writeNotices(user, items) {
  try { localStorage.setItem(KEY, JSON.stringify({ user, items: items.slice(0, MAX) })); } catch { /* storage blocked */ }
}

// addNotice puts a release on top; the same chapter twice is kept once.
export function addNotice(items, release) {
  const key = release.manga_id + "#" + release.chapter;
  const notice = { key, mangaId: release.manga_id, title: release.manga_title, chapter: release.chapter, at: (release.timestamp || Date.now() / 1000) * 1000, read: false };
  return [notice, ...items.filter((n) => n.key !== key)].slice(0, MAX);
}

export const unreadCount = (items) => items.filter((n) => !n.read).length;
