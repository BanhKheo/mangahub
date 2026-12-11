import { icon } from "../icons/icons.js";
import { coverURL } from "../reader/api.js";
import { paths } from "../routing/router.js";
import { libraryStore } from "../store/library.js";
import { el } from "../ui/dom.js";

// The manga behind each card, for the hover info card (C-11).
export const cardManga = new WeakMap();

export const STATUSES = [
  ["reading", "Reading"], ["completed", "Completed"], ["plan_to_read", "Plan to read"],
  ["on_hold", "On hold"], ["dropped", "Dropped"],
];

// Covers come from MangaDex through the API server (browsers cannot load
// MangaDex images directly). Titles MangaDex does not have get a placeholder.
export function cover(m) {
  const img = el("img", { class: "cover", src: coverURL(m.id), alt: "", loading: "lazy" });
  img.addEventListener("error", () => img.replaceWith(placeholder(m)), { once: true });
  return img;
}

function placeholder(m) {
  // No cover art: a screentone placeholder. The tone is picked from the id so a
  // title always gets the same one and a page of results does not look uniform.
  let h = 0;
  for (const ch of String(m.id ?? m.title)) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return el("div", { class: "cover tone-" + (h % 5), "aria-hidden": "true", text: m.title.slice(0, 1).toUpperCase() });
}

export function chapterText(n, total) {
  return n + "/" + (total > 0 ? total : "?");
}

// A manga card: cover with its status badge, then chapter count, title,
// author. It is a link, so middle-click and "open in new tab" work. sub
// replaces the author line and chapter the "Ch. N" line when given.
export function card(m, { href = "#" + paths.manga(m.id), chapter = null, sub = null } = {}) {
  const a = el("a", { class: "manga", href, "data-id": m.id },
    el("span", { class: "frame" }, cover(m), m.status ? el("span", { class: "badge " + m.status, text: m.status }) : null),
    el("span", { class: "meta" },
      el("span", { class: "ch mono", text: chapter ?? (m.total_chapters ? "Ch. " + m.total_chapters : "Ch. ?") }),
      el("span", { class: "title", text: m.title }),
      el("span", { class: "sub", text: sub ?? m.author })));
  if (m.description != null) cardManga.set(a, m);
  markCard(a);
  return a;
}

// C-10: a bookmark on the cover of every card whose title is in the
// member's library. It reads the store, so it costs no request, and every
// card on the page follows when the library changes.
function markCard(a) {
  const entry = libraryStore.get(a.dataset.id);
  const mark = a.querySelector(".lib-mark");
  if (!entry) return mark?.remove();
  const label = "In your library: " + (STATUSES.find(([v]) => v === entry.status)?.[1] || "saved");
  if (mark) return mark.setAttribute("title", label);
  a.querySelector(".frame").append(el("span", { class: "lib-mark", title: label, role: "img", "aria-label": label }, icon("bookmark")));
}
libraryStore.subscribe(() => {
  for (const a of document.querySelectorAll("a.manga[data-id]")) markCard(a);
});

// A compact row (C-12): a small cover, the title and one line under it.
// Used by Recommended, search suggestions and the Browse list view, which
// adds the description.
export function mangaRow(m, { href = "#" + paths.manga(m.id), description = false, tag = "a", attrs = {} } = {}) {
  const sub = (m.genres?.[0] || "Manga") + " · Ch. " + (m.total_chapters || "?");
  return el(tag, tag === "a" ? { class: "rec", href, ...attrs } : { class: "rec", ...attrs },
    el("span", { class: "rec-cover" }, cover(m)),
    el("span", { class: "rec-text" },
      el("span", { class: "rec-title", text: m.title }),
      el("span", { class: "rec-sub mono", text: description ? m.author + " · " + sub : sub }),
      description ? el("span", { class: "rec-desc", text: m.description }) : null));
}
