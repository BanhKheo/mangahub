import { el } from "../ui.js";

export const STATUSES = [
  ["reading", "Reading"], ["completed", "Completed"], ["plan_to_read", "Plan to read"],
  ["on_hold", "On hold"], ["dropped", "Dropped"],
];

export function cover(m) {
  if (m.cover_url) return el("img", { class: "cover", src: m.cover_url, alt: "", loading: "lazy", referrerpolicy: "no-referrer" });
  return el("div", { class: "cover", text: m.title.slice(0, 1).toUpperCase() });
}

export function chapterText(n, total) {
  return n + "/" + (total > 0 ? total : "?");
}
