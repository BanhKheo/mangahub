import { aborted } from "../api/http.js";
import { navigate, paths, routeSignal } from "../routing/router.js";
import { $, el } from "../ui/dom.js";
import { emptyState, errorState } from "../ui/empty.js";
import { pager } from "../ui/pager.js";
import { done, loading } from "../ui/skeleton.js";
import { CATALOGUE_STATUSES, GENRES } from "./genres.js";
import { card, mangaRow } from "./ui.js";
import { LETTERS, MAX_GENRES, SORTS, heading, parseBrowse } from "./filters.js";

const PAGE_SIZE = 24;
const VIEW_KEY = "mh_browse_view";

// Browse (P-2): the whole catalogue or search results, at
// #/browse?q=&genre=&status=&sort=&letter=&page=&view=. Everything is in
// the URL (P-2a), so refresh, Back and a shared link keep the filters.
export function bindBrowse({ manga }) {
  let shown = null;     // key of the results on screen (filters + page)
  let items = [];       // the results on screen, kept for a view switch
  let total = 0;
  let seq = 0;          // only the newest search may fill the grid
  let filters = { q: "", genres: [], status: "", sort: "", letter: "", page: 1, view: "grid" };

  // Fill the controls from the shared lists.
  $("#genre-options").append(...GENRES.map((g) => el("label", { class: "genre-option" },
    el("input", { type: "checkbox", name: "genre", value: g }), el("span", { text: g }))));
  $("#filter-status").replaceChildren(el("option", { value: "", text: "Any status" }), ...CATALOGUE_STATUSES.map(([v, t]) => el("option", { value: v, text: t })));
  $("#filter-sort").replaceChildren(...SORTS.map(([v, t]) => el("option", { value: v, text: t })));

  // A filter change is a new URL (a new history entry) on page 1.
  $("#browse-filters").onchange = () => {
    const genres = [...document.querySelectorAll("#genre-options input:checked")].map((i) => i.value);
    if (genres.length > MAX_GENRES) {
      // The API takes five; undo the sixth tick.
      for (const i of document.querySelectorAll("#genre-options input")) i.checked = filters.genres.includes(i.value);
      return;
    }
    go({ ...filters, genres, status: $("#filter-status").value, sort: $("#filter-sort").value, page: 1 });
  };

  // The genre list is a disclosure; Escape or a click outside closes it.
  const pick = $("#genre-pick");
  document.addEventListener("pointerdown", (e) => { if (pick.open && !pick.contains(e.target)) pick.open = false; });
  pick.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && pick.open) { e.stopPropagation(); pick.open = false; $("#genre-summary").focus(); }
  });
  $("#browse-filters").onsubmit = (e) => e.preventDefault();
  for (const v of ["grid", "list"]) {
    $("#view-" + v).onclick = () => {
      try { localStorage.setItem(VIEW_KEY, v); } catch { /* storage blocked */ }
      go({ ...filters, view: v }, { replace: true });
    };
  }

  // The grid is the default view, so it is left out of the URL.
  const urlOf = (f) => paths.browse({
    q: f.q, genre: (f.genres || []).join(","), status: f.status, sort: f.sort, letter: f.letter,
    page: f.page, view: f.view === "grid" ? "" : f.view,
  });
  function go(next, opts) {
    navigate(urlOf(next), opts);
  }

  // ---------- phone filter sheet (P-2f) ----------
  // On small screens the filter form moves into a bottom sheet; changes
  // apply at once and the results update behind it.
  const sheet = $("#filter-sheet");
  $("#filters-btn").onclick = () => {
    $("#sheet-body").append($("#browse-filters"));
    sheet.showModal();
  };
  sheet.addEventListener("close", () => $("#filters-btn").after($("#browse-filters")));
  sheet.addEventListener("click", (e) => { if (e.target === sheet) sheet.close(); });
  $("#sheet-done").onclick = () => sheet.close();
  $("#sheet-clear").onclick = () => go({ q: filters.q, view: filters.view, page: 1 });

  // show renders the route's query. It searches only when the filters or
  // page changed; a view switch re-renders what is already loaded.
  function show(query) {
    let view = query.view;
    if (view !== "list" && view !== "grid") {
      try { view = localStorage.getItem(VIEW_KEY) === "list" ? "list" : "grid"; } catch { view = "grid"; }
    }
    filters = { ...parseBrowse(query), view };
    for (const i of document.querySelectorAll("#genre-options input")) i.checked = filters.genres.includes(i.value);
    $("#genre-summary").textContent = filters.genres.length ? "Genres (" + filters.genres.length + ")" : "All genres";
    $("#filter-status").value = filters.status;
    $("#filter-sort").value = filters.sort;
    $("#search-q").value = filters.q;
    for (const v of ["grid", "list"]) $("#view-" + v).setAttribute("aria-pressed", String(v === view));
    const active = filters.genres.length + (filters.status ? 1 : 0);
    $("#filters-btn span").textContent = active ? "Filters (" + active + ")" : "Filters";
    $("#all-title").textContent = heading(filters);
    document.title = heading(filters) + " · MangaHub";
    renderLetters();

    const key = JSON.stringify([filters.q, filters.genres, filters.status, filters.sort, filters.letter, filters.page]);
    if (shown === key) { render(); return; }
    return search(key);
  }

  async function search(key) {
    const my = ++seq;
    const box = $("#results");
    const f = filters;
    shown = key; // set back on failure, so the next visit tries again
    box.className = f.view === "list" ? "result-list" : "grid";
    loading(box, f.view === "list" ? "rec" : "card", 12);
    $("#pager").replaceChildren();
    let data;
    try {
      data = await manga.search({
        q: f.q, genre: f.genres.join(","), status: f.status, sort: f.sort,
        starts_with: f.letter.toLowerCase(), limit: PAGE_SIZE, offset: (f.page - 1) * PAGE_SIZE,
      }, { signal: routeSignal() });
    } catch (err) {
      if (my !== seq) return;
      shown = null;
      if (aborted(err)) return; // the route changed; the next visit searches again
      done(box);
      $("#result-count").textContent = "";
      box.replaceChildren(errorState("Could not load manga", err, () => search(key)));
      return;
    }
    if (my !== seq) return;
    done(box);
    items = data.items;
    total = data.total;
    $("#result-count").textContent = total ? total + (total === 1 ? " title" : " titles") : "";
    render();
  }

  function render() {
    const box = $("#results");
    const f = filters;
    box.className = f.view === "list" ? "result-list" : "grid";
    if (!items.length) {
      const filtered = f.q || f.genres.length || f.status || f.letter;
      box.replaceChildren(emptyState({
        title: f.page > 1 ? "No page " + f.page : "No manga match these filters",
        text: filtered ? "Pick fewer genres, clear the status or letter, or search a shorter part of the title." : "The catalogue is empty.",
        action: filtered ? { label: "Clear filters", href: "#" + urlOf({ view: f.view }) } : null,
      }));
    } else {
      box.replaceChildren(...items.map((m) => (f.view === "list" ? mangaRow(m, { description: true }) : card(m))));
    }
    $("#pager").replaceChildren(pager({
      page: f.page,
      pages: Math.max(1, Math.ceil(total / PAGE_SIZE)),
      href: (n) => "#" + urlOf({ ...f, page: n }),
      go: (n) => go({ ...f, page: n }),
    }));
  }

  // P-2d: links, so each letter is a URL; the current one is marked.
  function renderLetters() {
    const f = filters;
    const link = (letter, text, label) => el("a", {
      href: "#" + urlOf({ ...f, letter, page: 1 }), text, "aria-label": label,
      ...(f.letter === letter ? { "aria-current": "true" } : {}),
    });
    $("#letters").replaceChildren(
      link("", "All", "All titles"),
      ...LETTERS.map((l) => link(l, l, l === "#" ? "Titles starting with a digit or symbol" : "Titles starting with " + l)));
  }

  return { show };
}
