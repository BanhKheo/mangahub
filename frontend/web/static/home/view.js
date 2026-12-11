import { icon } from "../icons/icons.js";
import { POPULAR_GENRES } from "../manga/genres.js";
import { card, chapterText, cover } from "../manga/ui.js";
import { coverURL } from "../reader/api.js";
import { paths } from "../routing/router.js";
import { busy } from "../ui/busy.js";
import { $, el } from "../ui/dom.js";
import { errorState } from "../ui/empty.js";
import { done, loading } from "../ui/skeleton.js";
import { toast } from "../ui/toast.js";

const SPOTLIGHT = 5;   // titles in the spotlight
const ROW = 18;        // cards in the Ongoing row

// Home (P-1) answers "what should I read?": a spotlight of big ongoing
// series, the member's Continue reading row, every ongoing series, and
// genre chips into Browse.
export function bindHome({ manga, library, session, requireLogin }) {
  let ongoing = null;    // ongoing titles, loaded once per visit to the site
  let loadingOngoing = false;
  let slides = [];
  let slide = 0;

  $("#home-genres").replaceChildren(...POPULAR_GENRES.map((g) =>
    el("a", { class: "chip genre-chip", href: "#" + paths.browse({ genre: g }), text: g })));
  for (const [id, dir] of [["#ongoing-prev", -1], ["#ongoing-next", 1]]) $(id).onclick = () => scrollRow($("#ongoing-row"), dir);

  // ---------- spotlight and ongoing ----------
  // The spotlight shows the ongoing titles with the most chapters, until the
  // API can rank titles itself.
  async function loadOngoing() {
    if (loadingOngoing) return;
    loadingOngoing = true;
    const spot = $("#spotlight"), row = $("#ongoing-row");
    loading(spot, "head", 1);
    loading(row, "card", 6);
    try {
      ongoing = (await manga.search({ status: "ongoing", limit: 100, offset: 0 })).items;
    } catch (err) {
      ongoing = null;
      done(spot); done(row);
      spot.replaceChildren(errorState("Could not load the spotlight", err, loadOngoing));
      row.replaceChildren(errorState("Could not load ongoing series", err, loadOngoing));
      return;
    } finally { loadingOngoing = false; }
    done(spot); done(row);
    slides = [...ongoing].sort((a, b) => b.total_chapters - a.total_chapters).slice(0, SPOTLIGHT);
    slide = 0;
    renderSpotlight();
    $("#ongoing-shelf").hidden = !ongoing.length;
    row.replaceChildren(...ongoing.slice(0, ROW).map((m) => card(m)));
  }

  function renderSpotlight() {
    const spot = $("#spotlight");
    spot.hidden = !slides.length;
    if (!slides.length) return;
    const m = slides[slide];
    const bookmark = el("button", { class: "pill-btn", type: "button" }, icon("bookmark"), el("span", { text: "Bookmark" }));
    bookmark.onclick = () => requireLogin("Sign in to add " + m.title + " to your library.", () => busy(bookmark, async () => {
      try { await library.add(m.id, "plan_to_read"); toast("Added " + m.title + " to your library"); } catch (err) { toast(err.message, "error"); }
    }));
    const dots = slides.map((s, i) => el("button", {
      class: "spot-dot", type: "button", "data-act": "dot", "aria-label": "Show " + s.title, ...(i === slide ? { "aria-current": "true" } : {}),
      onclick: () => go(i),
    }));
    spot.replaceChildren(
      el("div", { class: "spot-bg", "aria-hidden": "true" }, el("img", { src: coverURL(m.id), alt: "" })),
      el("div", { class: "spot-slide", role: "group", "aria-roledescription": "slide", "aria-label": (slide + 1) + " of " + slides.length },
        el("a", { class: "spot-cover", href: "#" + paths.manga(m.id), tabindex: "-1", "aria-hidden": "true" }, cover(m)),
        el("div", { class: "spot-info" },
          el("div", { class: "tags" },
            el("a", { class: "chip status " + m.status, href: "#" + paths.browse({ status: m.status }), text: m.status }),
            ...m.genres.slice(0, 3).map((g) => el("a", { class: "chip", href: "#" + paths.browse({ genre: g }), text: g }))),
          el("h2", {}, el("a", { href: "#" + paths.manga(m.id), text: m.title })),
          el("p", { class: "spot-meta mono", text: m.author + " · " + m.total_chapters + " chapters" }),
          el("p", { class: "spot-desc", text: m.description }),
          el("div", { class: "spot-actions" },
            el("a", { class: "pill-btn primary btn-link", href: "#" + paths.manga(m.id, { start: true }) }, icon("book"), el("span", { text: "Start reading" })),
            bookmark))),
      el("div", { class: "spot-nav" },
        el("button", { class: "round", type: "button", "aria-label": "Previous title", "data-act": "prev", onclick: () => go(slide - 1) }, icon("chevron-left")),
        el("div", { class: "spot-dots" }, ...dots),
        el("button", { class: "round", type: "button", "aria-label": "Next title", "data-act": "next", onclick: () => go(slide + 1) }, icon("chevron-right"))));
  }

  function go(i) {
    slide = (i + slides.length) % slides.length;
    const act = $("#spotlight").contains(document.activeElement) ? document.activeElement.dataset.act : null;
    renderSpotlight();
    // Keep focus on the arrow, or on the dot of the slide now shown.
    if (act) $(act === "dot" ? "#spotlight .spot-dot[aria-current]" : `#spotlight [data-act=${act}]`)?.focus();
  }

  // ---------- continue reading (members) ----------
  // Library entries being read, most recently updated first. Each card
  // opens the reader at the next chapter.
  async function loadContinue() {
    const shelf = $("#continue-shelf"), row = $("#continue-row");
    if (!session.token) { shelf.hidden = true; return; }
    shelf.hidden = false;
    if (!row.childElementCount) loading(row, "card", 6);
    let data;
    try { data = await library.list("reading"); } catch (err) {
      done(row);
      row.replaceChildren(errorState("Could not load what you are reading", err, loadContinue));
      return;
    }
    done(row);
    shelf.hidden = !data.items.length;
    row.replaceChildren(...data.items.map((e) => card(
      { id: e.manga_id, title: e.manga_title },
      { href: "#" + paths.manga(e.manga_id, { start: true }), chapter: "Next: ch. " + (e.current_chapter + 1), sub: "Read " + chapterText(e.current_chapter, e.total_chapters) })));
  }

  return {
    load() {
      if (!ongoing) loadOngoing();
      loadContinue();
    },
  };
}

export function scrollRow(row, dir) {
  row.scrollBy({ left: dir * row.clientWidth * 0.9, behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
}
