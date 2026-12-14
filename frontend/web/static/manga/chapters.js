// Pure helpers for chapter lists, shared by the manga page and the reader
// and covered by unit tests (A-16). A chapter is the API's
// { id, chapter, volume, title, group, external_url }; one with an
// external_url is an official release hosted by its publisher.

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

// stepChapter finds the readable chapter that comes after (dir +1) or
// before (dir -1) the current one; -1 when there is none.
//
// MangaDex often holds several uploads of one chapter (two groups, or a fan
// translation and an official one), and an upload without a volume is
// listed after all the others. So a numbered chapter steps by number, not by
// position: to the nearest number past this one, skipping other uploads of
// the same number, and, when that number has several uploads, to the one
// by the same group if there is one. An unnumbered chapter (a oneshot)
// steps by position.
export function stepChapter(chapters, current, dir) {
  const here = chapters[current];
  const at = here ? parseFloat(here.chapter) : NaN;
  if (Number.isNaN(at)) {
    let i = current + dir;
    while (i >= 0 && i < chapters.length && !readable(chapters, i)) i += dir;
    return readable(chapters, i) ? i : -1;
  }
  let best = -1, bestAt = 0;
  chapters.forEach((ch, k) => {
    const v = parseFloat(ch.chapter);
    if (!readable(chapters, k) || Number.isNaN(v) || (dir > 0 ? v <= at : v >= at)) return;
    const closer = best < 0 || (dir > 0 ? v < bestAt : v > bestAt);
    const sameGroup = v === bestAt && here.group && ch.group === here.group && chapters[best].group !== here.group;
    if (closer || sameGroup) { best = k; bestAt = v; }
  });
  return best;
}

// Publishers whose official chapters MangaDex links to, by host.
const PUBLISHERS = {
  "mangaplus.shueisha.co.jp": "MANGA Plus",
  "viz.com": "VIZ",
  "comikey.com": "Comikey",
  "azuki.co": "Azuki",
  "inkr.com": "INKR",
  "kmanga.kodansha.com": "K MANGA",
  "mangamo.com": "Mangamo",
  "webtoons.com": "WEBTOON",
  "tapas.io": "Tapas",
  "bilibilicomics.com": "BILIBILI COMICS",
  "yenpress.com": "Yen Press",
  "j-novel.club": "J-Novel Club",
};

// publisher names the site an official chapter links to: a known
// publisher's name, else the link's host without "www.".
export function publisher(url) {
  let host;
  try { host = new URL(url).hostname.toLowerCase().replace(/^www\./, ""); } catch { return "the publisher's site"; }
  for (const [domain, name] of Object.entries(PUBLISHERS)) {
    if (host === domain || host.endsWith("." + domain)) return name;
  }
  return host;
}

// startIndex picks where "Start reading" / "Continue" opens: the first
// readable chapter numbered after readUpTo, else the first readable one.
export function startIndex(chapters, readUpTo = 0) {
  const next = readUpTo + 1;
  let i = chapters.findIndex((ch, n) => readable(chapters, n) && Number(ch.chapter) >= (readUpTo > 0 ? next : 0));
  if (i < 0) i = chapters.findIndex((_, n) => readable(chapters, n));
  return i;
}
