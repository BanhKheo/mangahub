// Pure helpers for chapter lists, shared by the manga page and the reader
// and covered by unit tests (A-16). A chapter is the API's
// { id, chapter, volume, title, group, external_url }.

// filterChapters gives [chapter, index] pairs for the manga page's list:
// only chapter numbers starting with find, newest first when asked.
export function filterChapters(chapters, { find = "", newestFirst = false } = {}) {
  let rows = chapters.map((ch, i) => [ch, i]);
  if (find) rows = rows.filter(([ch]) => (ch.chapter || "").startsWith(find));
  if (newestFirst) rows.reverse();
  return rows;
}

// readable says whether chapter i can open in the reader (licensed
// chapters only link to the publisher's site).
export function readable(chapters, i) {
  return i >= 0 && i < chapters.length && !chapters[i].external_url;
}

// stepChapter finds the next readable chapter from current in direction
// dir (+1 or -1), skipping off-site ones; -1 when there is none.
export function stepChapter(chapters, current, dir) {
  let i = current + dir;
  while (i >= 0 && i < chapters.length && !readable(chapters, i)) i += dir;
  return readable(chapters, i) ? i : -1;
}

// startIndex picks where "Start reading" / "Continue" opens: the first
// readable chapter numbered after readUpTo, else the first readable one.
export function startIndex(chapters, readUpTo = 0) {
  const next = readUpTo + 1;
  let i = chapters.findIndex((ch, n) => readable(chapters, n) && Number(ch.chapter) >= (readUpTo > 0 ? next : 0));
  if (i < 0) i = chapters.findIndex((_, n) => readable(chapters, n));
  return i;
}
