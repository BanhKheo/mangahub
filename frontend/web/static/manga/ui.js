import { el } from "../ui.js";
import { coverURL } from "../reader/api.js";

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
