import { icon } from "../icons/icons.js";
import { card, chapterText, cover, STATUSES } from "../manga/ui.js";
import { paths, setPath } from "../routing/router.js";
import { busy } from "../ui/busy.js";
import { $, el } from "../ui/dom.js";
import { emptyState, errorState } from "../ui/empty.js";
import { done, loading } from "../ui/skeleton.js";
import { ago } from "../ui/time.js";
import { toast } from "../ui/toast.js";

const SORTS = {
  updated: (a, b) => b.updated_at - a.updated_at,
  title: (a, b) => a.manga_title.localeCompare(b.manga_title),
  progress: (a, b) => progress(b) - progress(a) || b.updated_at - a.updated_at,
};
const HISTORY = "history";

function progress(e) {
  return e.total_chapters > 0 ? Math.min(1, e.current_chapter / e.total_chapters) : 0;
}

// My library (P-5): one tab per status with counts (C-39) and a History tab
// (P-6). The tab, sort and view live in the URL:
// #/library?tab=completed&sort=title&view=list.
export function bindLibrary({ library, readingHistory }) {
  let seq = 0;      // only the newest load may fill the page
  let items = [];   // every entry, from the last load
  let state = { tab: "", sort: "updated", view: "grid" };
  const box = $("#library");

  // show runs for every /library URL. A change of tab, sort or view only
  // redraws; opening the page loads the entries again.
  async function show(query, { quiet = false } = {}) {
    state = {
      tab: query.tab || "",
      sort: SORTS[query.sort] ? query.sort : "updated",
      view: query.view === "list" ? "list" : "grid",
    };
    syncTools();
    if (quiet && items.length) return render();
    const mySeq = ++seq;
    if (!items.length) { box.classList.add("grid"); loading(box, "card", 6); }
    let data;
    try {
      data = await library.list("");
    } catch (err) {
      if (mySeq !== seq) return;
      done(box);
      box.classList.remove("grid");
      box.replaceChildren(errorState("Could not load your library", err, () => show(query)));
      return;
    }
    if (mySeq !== seq) return;
    done(box);
    box.classList.remove("grid");
    items = data.items;
    render();
  }

  // The first shelf with something on it, Reading first.
  function defaultTab() {
    return (STATUSES.find(([s]) => items.some((e) => e.status === s)) || ["reading"])[0];
  }

  function render() {
    const tab = state.tab || defaultTab();
    renderTabs(tab);
    if (tab === HISTORY) return renderHistory();
    if (!items.length) {
      box.replaceChildren(emptyState({ title: "Your library is empty", text: "Open a title and choose Bookmark to keep track of it here.", action: { label: "Browse manga", href: "#" + paths.browse() } }));
      return;
    }
    const shelf = items.filter((e) => e.status === tab).sort(SORTS[state.sort]);
    if (!shelf.length) {
      const label = STATUSES.find(([s]) => s === tab)?.[1] || tab;
      box.replaceChildren(emptyState({ title: "Nothing in " + label, text: "Change a title's status from the Bookmark button on its page." }));
      return;
    }
    box.replaceChildren(state.view === "list"
      ? el("div", { class: "lib-list" }, ...shelf.map(libraryRow))
      : el("div", { class: "grid lib-grid" }, ...shelf.map(libraryCard)));
  }

  function renderTabs(active) {
    const counts = Object.fromEntries(STATUSES.map(([s]) => [s, items.filter((e) => e.status === s).length]));
    const tab = (value, label, count) => el("a", {
      class: "tab", href: "#" + paths.library({ ...state, tab: value }),
      ...(value === active ? { "aria-current": "page" } : {}),
    }, el("span", { text: label }), count != null ? el("span", { class: "count", text: String(count) }) : null);
    $("#lib-tabs").replaceChildren(
      ...STATUSES.map(([s, label]) => tab(s, label, counts[s])),
      tab(HISTORY, "History", null));
    const history = active === HISTORY;
    $("#lib-sort").hidden = history;
    $(".lib-tools .view-toggle").hidden = history;
  }

  // ---------- C-38: a cover card with progress and Continue ----------
  function libraryCard(e) {
    const m = { id: e.manga_id, title: e.manga_title, total_chapters: e.total_chapters };
    const pct = Math.round(progress(e) * 100);
    const finished = e.total_chapters > 0 && e.current_chapter >= e.total_chapters;
    return el("div", { class: "lib-card" },
      card(m, { chapter: "Ch. " + chapterText(e.current_chapter, e.total_chapters), sub: "Updated " + ago(e.updated_at * 1000) }),
      el("div", { class: "bar", role: "progressbar", "aria-label": e.manga_title + " progress", "aria-valuemin": 0, "aria-valuemax": 100, "aria-valuenow": pct },
        el("div", { style: "width:" + pct + "%" })),
      finished
        ? el("a", { class: "pill-btn btn-link", href: "#" + paths.manga(e.manga_id), text: "Open" })
        : el("a", { class: "pill-btn btn-link primary", href: "#" + paths.manga(e.manga_id, { start: true }) },
          icon("book"), el("span", { text: e.current_chapter > 0 ? "Continue ch. " + (e.current_chapter + 1) : "Start reading" })));
  }

  // ---------- list view: the editable rows ----------
  function libraryRow(e) {
    const chapter = el("input", { type: "number", min: 0, value: e.current_chapter, "aria-label": "Chapter" });
    const rating = el("select", { "aria-label": "Rating" }, el("option", { value: 0, text: "No rating" }),
      ...[10, 9, 8, 7, 6, 5, 4, 3, 2, 1].map((n) => el("option", { value: n, text: n + "/10" })));
    rating.value = e.rating;
    const save = async (body) => {
      try {
        await library.update(e.manga_id, body);
        toast("Saved " + e.manga_title);
        await show(currentQuery());
      } catch (err) { toast(err.message, "error"); }
    };
    chapter.onchange = () => save({ current_chapter: Number(chapter.value) });
    rating.onchange = () => save({ rating: Number(rating.value) });
    const next = el("button", { type: "button", class: "pill-btn", text: "+1 chapter", title: "Mark the next chapter read" });
    next.onclick = () => busy(next, () => save({ current_chapter: e.current_chapter + 1 }));
    const pct = Math.round(progress(e) * 100);
    return el("div", { class: "lib-row" },
      el("div", { class: "t-cell" },
        el("a", { class: "t", href: "#" + paths.manga(e.manga_id), text: e.manga_title }),
        el("div", { class: "bar", role: "progressbar", "aria-label": e.manga_title + " progress", "aria-valuemin": 0, "aria-valuemax": 100, "aria-valuenow": pct },
          el("div", { style: "width:" + pct + "%" }))),
      el("span", { class: "ch", text: chapterText(e.current_chapter, e.total_chapters) }),
      chapter,
      next,
      rating);
  }

  // ---------- P-6: reading history (server and this device) ----------
  async function renderHistory() {
    const mySeq = ++seq;
    if (!box.querySelector(".history")) loading(box, "rec", 4);
    const { items: list, synced } = await readingHistory.list();
    if (mySeq !== seq) return;
    done(box);
    if (!list.length) {
      box.replaceChildren(emptyState({ title: "No chapters read yet", text: "Chapters you open in the reader are listed here, newest first.", action: { label: "Browse manga", href: "#" + paths.browse() } }));
      return;
    }
    box.replaceChildren(
      el("div", { class: "history-head" },
        el("p", { class: "muted", text: (list.length === 1 ? "The last chapter" : "The last " + list.length + " chapters") + " you opened" + (synced ? " on any device." : " on this device.") }),
        el("button", { class: "link", type: "button", text: "Clear history", onclick: (e) => busy(e.currentTarget, async () => {
          try { await readingHistory.clear(); toast("History cleared"); render(); } catch (err) { toast(err.message, "error"); }
        }) })),
      el("ol", { class: "history" }, ...list.map((h) => el("li", { class: "history-row" },
        el("a", { class: "rec-cover", href: "#" + paths.manga(h.mangaId), tabindex: "-1", "aria-hidden": "true" }, cover({ id: h.mangaId, title: h.title })),
        el("div", { class: "history-text" },
          el("a", { class: "history-title", href: "#" + paths.manga(h.mangaId), text: h.title }),
          el("span", { class: "mono muted", text: h.chapter + " · " + ago(h.at) })),
        el("a", { class: "pill-btn btn-link", href: "#" + paths.read(h.mangaId, h.chapterId), "aria-label": "Resume " + h.title + " " + h.chapter, text: "Resume" })))));
  }

  // ---------- tools ----------
  function currentQuery() {
    return { tab: state.tab, sort: state.sort, view: state.view };
  }
  function syncTools() {
    $("#lib-sort").value = state.sort;
    $("#lib-grid").setAttribute("aria-pressed", String(state.view === "grid"));
    $("#lib-list").setAttribute("aria-pressed", String(state.view === "list"));
  }
  // Sort and view rewrite the URL without a reload, then redraw.
  function set(change) {
    const q = { ...currentQuery(), ...change };
    setPath(paths.library(q));
    show(q, { quiet: true });
  }
  $("#lib-sort").onchange = (e) => set({ sort: e.target.value });
  $("#lib-grid").onclick = () => set({ view: "grid" });
  $("#lib-list").onclick = () => set({ view: "list" });

  return { show, refresh: () => show(currentQuery(), { quiet: true }) };
}
