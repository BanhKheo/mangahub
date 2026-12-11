import { navigate, paths } from "../routing/router.js";
import { $, el } from "../ui/dom.js";
import { emptyState, errorState } from "../ui/empty.js";
import { pager } from "../ui/pager.js";
import { done, loading } from "../ui/skeleton.js";
import { CATALOGUE_STATUSES, GENRES } from "./genres.js";
import { card, mangaRow } from "./ui.js";

const PAGE_SIZE = 24;
const VIEW_KEY = "mh_browse_view";

// Browse (P-2): the whole catalogue or search results, at
// #/browse?q=&genre=&status=&page=&view=. Everything is in the URL (P-2a),
// so refresh, Back and a shared link keep the filters.
export function bindBrowse({ manga }) {
  let shown = null;     // key of the results on screen (filters + page)
  let items = [];       // the results on screen, kept for a view switch
  let total = 0;
  let seq = 0;          // only the newest search may fill the grid
  let filters = { q: "", genre: "", status: "", page: 1, view: "grid" };

  // Fill the selects from the shared lists.
  $("#filter-genre").replaceChildren(el("option", { value: "", text: "All genres" }), ...GENRES.map((g) => el("option", { value: g, text: g })));
  $("#filter-status").replaceChildren(el("option", { value: "", text: "Any status" }), ...CATALOGUE_STATUSES.map(([v, t]) => el("option", { value: v, text: t })));

  // A filter change is a new URL (a new history entry) on page 1.
  $("#browse-filters").onchange = () => go({ ...filters, genre: $("#filter-genre").value, status: $("#filter-status").value, page: 1 });
  $("#browse-filters").onsubmit = (e) => e.preventDefault();
  for (const v of ["grid", "list"]) {
    $("#view-" + v).onclick = () => {
      try { localStorage.setItem(VIEW_KEY, v); } catch { /* storage blocked */ }
      go({ ...filters, view: v }, { replace: true });
    };
  }

  // The grid is the default view, so it is left out of the URL.
  const urlOf = (f) => paths.browse({ ...f, view: f.view === "grid" ? "" : f.view });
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
    filters = { q: (query.q || "").trim(), genre: query.genre || "", status: query.status || "", page: Math.max(1, Math.floor(Number(query.page)) || 1), view };
    $("#filter-genre").value = filters.genre;
    $("#filter-status").value = filters.status;
    $("#search-q").value = filters.q;
    for (const v of ["grid", "list"]) $("#view-" + v).setAttribute("aria-pressed", String(v === view));
    const active = (filters.genre ? 1 : 0) + (filters.status ? 1 : 0);
    $("#filters-btn span").textContent = active ? "Filters (" + active + ")" : "Filters";
    $("#all-title").textContent = heading(filters);
    document.title = heading(filters) + " · MangaHub";

    const key = JSON.stringify([filters.q, filters.genre, filters.status, filters.page]);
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
      data = await manga.search({ q: f.q, genre: f.genre, status: f.status, limit: PAGE_SIZE, offset: (f.page - 1) * PAGE_SIZE });
    } catch (err) {
      if (my !== seq) return;
      shown = null;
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
      const filtered = f.q || f.genre || f.status;
      box.replaceChildren(emptyState({
        title: f.page > 1 ? "No page " + f.page : "No manga match these filters",
        text: filtered ? "Clear the genre or status, or search a shorter part of the title." : "The catalogue is empty.",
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

  return { show };
}

function heading({ q, genre, status }) {
  if (q) return "Results for “" + q + "”";
  const st = status ? status.charAt(0).toUpperCase() + status.slice(1) + " " : "";
  if (genre) return st + genre + " manga";
  return status ? st + "manga" : "All manga";
}
