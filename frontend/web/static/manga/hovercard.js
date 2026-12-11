import { icon } from "../icons/icons.js";
import { paths } from "../routing/router.js";
import { busy } from "../ui/busy.js";
import { el } from "../ui/dom.js";
import { toast } from "../ui/toast.js";
import { cardManga } from "./ui.js";

const DELAY = 400;      // ms of hovering before the card shows
const HIDE_DELAY = 150; // grace period to move the pointer onto the card
const WIDTH = 320;
const GAP = 12;

// The hover info card (C-11): resting the mouse on a manga card for 400ms
// shows its description, genres, status and chapter count, with Start
// reading and Bookmark. Only for a mouse: touch screens skip it, and every
// detail is also on the manga page for keyboard users.
export function bindHoverCard({ library, requireLogin }) {
  const fine = matchMedia("(hover: hover) and (pointer: fine)");
  const box = el("div", { class: "hovercard" });
  box.hidden = true;
  document.body.append(box);
  let showTimer = 0, hideTimer = 0, anchor = null;

  document.addEventListener("mouseover", (e) => {
    if (!fine.matches) return;
    if (box.contains(e.target)) { clearTimeout(hideTimer); return; }
    const a = e.target.closest?.("a.manga");
    if (a && a === anchor && !box.hidden) { clearTimeout(hideTimer); return; }
    clearTimeout(showTimer);
    if (a && cardManga.has(a)) showTimer = setTimeout(() => show(a), DELAY);
    if (!box.hidden) hideTimer = setTimeout(hide, HIDE_DELAY);
  });
  document.addEventListener("mouseleave", hide);
  window.addEventListener("scroll", hide, { passive: true });
  window.addEventListener("hashchange", hide);
  document.addEventListener("keydown", (e) => { if (e.key === "Escape") hide(); });

  function hide() {
    clearTimeout(showTimer);
    clearTimeout(hideTimer);
    box.hidden = true;
    anchor = null;
  }

  function show(a) {
    if (!a.isConnected) return;
    const m = cardManga.get(a);
    anchor = a;
    const bookmark = el("button", { class: "pill-btn", type: "button" }, icon("bookmark"), el("span", { text: "Bookmark" }));
    bookmark.onclick = () => requireLogin("Sign in to add " + m.title + " to your library.", () => busy(bookmark, async () => {
      try { await library.add(m.id, "plan_to_read"); toast("Added " + m.title + " to your library"); } catch (err) { toast(err.message, "error"); }
    }));
    box.replaceChildren(
      el("p", { class: "hc-title", text: m.title }),
      el("div", { class: "tags" },
        el("a", { class: "chip status " + m.status, href: "#" + paths.browse({ status: m.status }), text: m.status }),
        el("span", { class: "chip mono", text: (m.total_chapters || "?") + " chapters" })),
      el("p", { class: "hc-desc", text: m.description || "No description yet." }),
      el("div", { class: "tags" }, ...m.genres.map((g) => el("a", { class: "chip", href: "#" + paths.browse({ genre: g }), text: g }))),
      el("div", { class: "hc-actions" },
        el("a", { class: "pill-btn primary btn-link", href: "#" + paths.manga(m.id, { start: true }) }, icon("book"), el("span", { text: "Start reading" })),
        bookmark));
    box.hidden = false;

    // Beside the card: on the right if it fits, else on the left; kept
    // inside the window vertically.
    const r = a.getBoundingClientRect();
    const left = r.right + GAP + WIDTH <= innerWidth - GAP ? r.right + GAP : Math.max(GAP, r.left - GAP - WIDTH);
    const top = Math.min(Math.max(GAP, r.top), innerHeight - box.offsetHeight - GAP);
    box.style.left = left + "px";
    box.style.top = Math.max(GAP, top) + "px";
  }
}
