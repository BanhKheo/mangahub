import { icon } from "../icons/icons.js";
import { stepChapter } from "../manga/chapters.js";
import { navigate, paths } from "../routing/router.js";
import { $, el } from "../ui/dom.js";
import { emptyState } from "../ui/empty.js";
import { typing } from "../ui/shortcuts.js";
import { done, loading } from "../ui/skeleton.js";
import { toast } from "../ui/toast.js";
import { bindImmersive } from "./immersive.js";
import { createPages } from "./pages.js";
import { bindPicker } from "./picker.js";
import { createProgress, savedPage, savePage } from "./progress.js";
import { originalLanguage } from "./api.js";
import { bindSettings, readingDirection } from "./settings.js";

const MAX_LIST_PAGES = 10;   // how far to page through a chapter list for a shared link
const PRELOAD_AT = 0.7;      // share of a chapter read before the next one loads (R-5)
const PRELOAD_IMAGES = 3;    // first pages of the next chapter fetched ahead
const CACHED_CHAPTERS = 6;   // page lists kept in memory

// The reader page: one chapter's pages, at #/read/:mangaId/:chapterId. It
// reuses the chapter list the manga page loaded, so Previous / Next work; a
// shared link loads the list itself, and the list grows past the first 100
// chapters when needed (R-3).
// Pages come from MangaDex through the API server, and every chapter credits
// its scanlation group and MangaDex at the top and in the end card.
export function bindReader({ api, manga: mangaApi, library, readingHistory }) {
  let manga = null;    // the MangaHub manga being read
  let mine = null;     // the user's library entry for it, if any
  let chapters = [];   // the loaded chapters, in reading order
  let total = 0;       // chapters on the server (0: not known yet)
  let lang = "en";
  let current = -1;    // index in chapters of the open chapter
  let atEnd = false;   // the end card is showing in a page mode
  let finishedId = ""; // chapter already saved as read in this visit
  let moreLoading = null;
  let pageCount = 0;   // pages in the open chapter (0 while it loads)
  const pageLists = new Map(); // chapter id -> page URLs (R-5)

  const page = $("#page-reader");
  const box = $("#reader-pages");
  const endCard = $("#reader-end");

  const settings = bindSettings({ onChange: applySettings });
  const immersive = bindImmersive({ bar: $("#reader-bar"), page, fullButton: $("#reader-full-btn") });
  const progress = createProgress({ library });
  const pages = createPages(box, { onPage, onEnd, onToggleBars: () => immersive.toggle() });
  const picker = bindPicker({
    chapters: () => chapters,
    current: () => current,
    readUpTo: () => mine?.current_chapter || 0,
    hasMore,
    loadMore,
    label: (ch) => label(ch),
    pick: go,
  });

  function label(ch) {
    let s = ch.chapter ? "Chapter " + ch.chapter : "Oneshot";
    if (ch.volume) s = "Vol. " + ch.volume + ", " + s;
    return s;
  }
  const shortLabel = (ch) => (ch.chapter ? "Ch. " + ch.chapter : "Oneshot");

  const indexOf = (chapterId) => chapters.findIndex((c) => c.id === chapterId);

  // ---------- chapter list ----------

  // prepare makes sure the reader holds manga id and a chapter list with
  // chapterId in it. It reports whether the chapter was found.
  async function prepare(id, chapterId, { lang: wanted, loaded, total: knownTotal }) {
    if (manga?.id === id && indexOf(chapterId) >= 0) return true;
    const m = await mangaApi.get(id);
    let list = loaded, count = knownTotal;
    if (!list.some((c) => c.id === chapterId)) {
      const found = await findList(id, wanted, chapterId);
      if (!found) return false;
      ({ list, count } = found);
    }
    manga = m;
    mine = m.my_entry || null;
    chapters = list;
    total = count;
    lang = wanted;
    finishedId = "";
    pageLists.clear();
    $("#reader-title").textContent = m.title;
    $("#reader-back").href = "#" + paths.manga(m.id);
    return true;
  }

  // findList pages through the chapter list until chapterId turns up.
  async function findList(id, wanted, chapterId) {
    let list = [];
    for (let n = 0, offset = 0; n < MAX_LIST_PAGES; n++) {
      const page = (await api.chapters(id, wanted, offset)).chapters;
      list = list.concat(page.items);
      if (page.items.some((c) => c.id === chapterId)) return { list, count: page.total };
      offset = page.offset + page.limit;
      if (offset >= page.total) break;
    }
    return null;
  }

  function hasMore() {
    return total === 0 || chapters.length < total;
  }

  // loadMore adds the next 100 chapters to the list (R-3).
  function loadMore() {
    if (moreLoading) return moreLoading;
    const forManga = manga.id;
    moreLoading = api.chapters(forManga, lang, chapters.length).then(({ chapters: page }) => {
      if (manga?.id !== forManga) return;
      const known = new Set(chapters.map((c) => c.id));
      chapters = chapters.concat(page.items.filter((c) => !known.has(c.id)));
      total = page.items.length ? page.total : chapters.length;
      updateNav();
      renderEnd();
      picker.refresh();
    }).catch((err) => {
      toast("Could not load more chapters: " + err.message, "error");
    }).finally(() => { moreLoading = null; });
    return moreLoading;
  }

  const step = (dir) => stepChapter(chapters, current, dir);

  // ---------- moving between chapters ----------

  // Chapters replace the history entry, so Back leaves the reader.
  function go(i) {
    navigate(paths.read(manga.id, chapters[i].id), { replace: true });
  }
  function prevChapter() {
    const i = step(-1);
    if (i >= 0) go(i);
  }
  // nextChapter loads more of the list first when the open chapter is the
  // last one loaded, so Next works past chapter 100.
  async function nextChapter() {
    let i = step(1);
    if (i < 0 && hasMore()) {
      await loadMore();
      i = step(1);
    }
    if (i >= 0) go(i);
    else toast("You are caught up: there is no next chapter in this language yet.");
  }

  function openChapter(chapterId) {
    enter();
    show(indexOf(chapterId));
  }

  async function show(i) {
    current = i;
    atEnd = false;
    const ch = chapters[i];
    document.title = label(ch) + " · " + manga.title + " · MangaHub";
    $("#reader-chapter-name").textContent = shortLabel(ch) + (ch.title ? ": " + ch.title : "");
    $("#reader-heading").textContent = manga.title + ", " + label(ch);
    $("#reader-chapter-btn").setAttribute("aria-label", "Chapter list (M). Open: " + label(ch));
    $("#reader-credit").replaceChildren(...credit(ch));
    readingHistory.record({ mangaId: manga.id, title: manga.title, chapterId: ch.id, chapter: shortLabel(ch) });
    updateNav();
    renderEnd();
    setCounter(0, 0);
    pageCount = 0;
    pages.clear();
    endCard.hidden = true;
    immersive.show();
    scrollTo(0, 0);

    let urls = pageLists.get(ch.id);
    if (!urls) {
      loading(box, "page", 3);
      try {
        urls = (await api.chapter(ch.id)).pages;
      } catch (err) {
        if (chapters[current] !== ch) return;
        done(box);
        box.replaceChildren(chapterError(err, () => show(i)));
        return;
      }
      if (chapters[current] !== ch) return; // the reader moved on while this loaded
      done(box);
      remember(ch.id, urls);
    }
    if (!urls.length) {
      box.replaceChildren(emptyState({ title: "This chapter has no pages", text: "MangaDex returned an empty chapter.", action: { label: "Open on MangaDex", href: "https://mangadex.org/chapter/" + ch.id } }));
      return;
    }
    pageCount = urls.length;
    pages.load(urls, effective(), { startAt: savedPage(ch.id) });
    syncEndCard();
  }

  // A 502 means the API server could not get the chapter from MangaDex
  // (R-9). The reader around it stays usable.
  function chapterError(err, retry) {
    const title = err.status === 502 ? "MangaDex did not answer" : "Could not load this chapter";
    const text = err.status === 502 ? "MangaDex may be busy. Wait a moment and try again." : err.message;
    return emptyState({ title, text, error: true, action: { label: "Try again", run: retry } });
  }

  function remember(id, urls) {
    pageLists.delete(id);
    pageLists.set(id, urls);
    for (const key of [...pageLists.keys()].slice(0, Math.max(0, pageLists.size - CACHED_CHAPTERS))) pageLists.delete(key);
  }

  function credit(ch) {
    return ["Translated by " + (ch.group || "an unknown group") + ". Hosted on MangaDex. ",
      el("a", { href: "https://mangadex.org/chapter/" + ch.id, target: "_blank", rel: "noopener", text: "Open on MangaDex" })];
  }

  function updateNav() {
    const prev = step(-1), next = step(1);
    for (const b of document.querySelectorAll(".reader-prev")) b.disabled = prev < 0;
    for (const b of document.querySelectorAll(".reader-next")) b.disabled = next < 0 && !hasMore();
  }

  // ---------- pages, progress and preloading ----------

  function onPage(n, count) {
    const ch = chapters[current];
    setCounter(n + 1, count);
    savePage(ch.id, n === count - 1 ? 0 : n);
    // In the strip, unloaded pages are short, so the last one can cross the
    // middle before anything was read: it counts only after a scroll.
    if (n === count - 1 && (pages.isPaged() || scrollY > 0)) finish();
    if ((n + 1) / count >= PRELOAD_AT) preloadNext();
  }

  function setCounter(n, count) {
    $("#reader-count").textContent = count ? n + " / " + count : "";
    const bar = $("#reader-progress");
    bar.setAttribute("aria-valuemax", String(count || 1));
    bar.setAttribute("aria-valuenow", String(n));
    bar.style.setProperty("--done", count ? (n / count) * 100 + "%" : "0%");
  }

  // finish saves the chapter as read, once per visit (R-4).
  function finish() {
    const ch = chapters[current];
    if (finishedId === ch.id) return;
    finishedId = ch.id;
    progress.finished(manga, mine, ch).then((entry) => { mine = entry; });
  }

  // preloadNext fetches the next chapter's page list and its first images
  // (R-5), so Next shows a page at once.
  function preloadNext() {
    const i = step(1);
    if (i < 0) {
      if (hasMore() && !moreLoading) loadMore();
      return;
    }
    const next = chapters[i];
    if (pageLists.has(next.id)) return;
    pageLists.set(next.id, null); // claimed, so it is fetched once
    api.chapter(next.id).then(({ pages: urls }) => {
      remember(next.id, urls);
      for (const src of urls.slice(0, PRELOAD_IMAGES)) new Image().src = src;
    }, () => pageLists.delete(next.id));
  }

  // A short last page may never reach the middle of the screen: in the
  // strip, the end card coming into view also counts as the last page.
  new IntersectionObserver((entries) => {
    if (!entries.some((e) => e.isIntersecting) || !pageCount || pages.isPaged() || scrollY === 0) return;
    onPage(pageCount - 1, pageCount);
  }, { threshold: 0.5 }).observe(endCard);

  function onEnd(reached) {
    atEnd = reached;
    syncEndCard();
    if (reached) {
      finish();
      scrollTo(0, 0);
      endCard.querySelector(".end-next")?.focus();
    }
  }

  // ---------- end card (R-7) ----------

  // The end card follows the strip; in the page modes it shows after the
  // last page.
  function syncEndCard() {
    endCard.hidden = pages.isPaged() ? !atEnd : false;
  }

  function renderEnd() {
    const ch = chapters[current];
    if (!ch) return;
    const i = step(1);
    const next = i >= 0 ? chapters[i] : null;
    const nextButton = next || hasMore()
      ? el("button", { type: "button", class: "primary pill-btn end-next", onclick: nextChapter },
        el("span", { text: next ? "Next: " + label(next) : "Next chapter" }), icon("chevron-right"))
      : el("p", { class: "end-caught", text: "You are caught up. No newer chapter in this language yet." });
    endCard.replaceChildren(
      el("p", { class: "end-kicker", text: ch.chapter ? "End of chapter " + ch.chapter : "End of the oneshot" }),
      el("h2", { class: "end-title", text: manga.title }),
      nextButton,
      el("div", { class: "end-links" },
        el("a", { class: "pill-btn btn-link", href: "#" + paths.manga(manga.id), text: "Back to chapters" }),
        el("a", { class: "pill-btn btn-link", href: "#" + paths.chat(manga.id), text: "Discuss in chat" })),
      el("p", { class: "credit" }, ...credit(ch)));
  }

  // ---------- settings ----------

  function applySettings(s) {
    if (!page.hidden) document.body.dataset.reader = s.background;
    immersive.setAlways(s.header === "always");
    pages.update(effective());
    if (!pages.isPaged()) atEnd = false;
    syncEndCard();
  }

  // enter and leave run as the reader opens and closes.
  function enter() {
    const s = settings.get();
    document.body.dataset.reader = s.background;
    immersive.setAlways(s.header === "always");
  }
  function leave() {
    delete document.body.dataset.reader;
    immersive.leave();
    for (const d of document.querySelectorAll("#reader-settings[open], #reader-picker[open]")) d.close();
  }

  // effective is the settings with "auto" direction resolved for this title.
  function effective() {
    const s = settings.get();
    return { ...s, direction: readingDirection(s.direction, manga ? originalLanguage(manga.id) : "") };
  }

  // ---------- buttons and keys (R-8) ----------

  for (const b of document.querySelectorAll(".reader-prev")) b.onclick = prevChapter;
  for (const b of document.querySelectorAll(".reader-next")) b.onclick = nextChapter;
  $("#reader-chapter-btn").onclick = () => picker.open();
  $("#reader-settings-btn").onclick = () => settings.open();
  $("#reader-settings-close").onclick = () => $("#reader-settings").close();

  document.addEventListener("keydown", (e) => {
    if (page.hidden || e.ctrlKey || e.metaKey || e.altKey || typing(e)) return;
    if (document.querySelector("dialog[open]")) return;
    const key = e.key.length === 1 ? e.key.toLowerCase() : e.key;
    if (key === "ArrowLeft" || key === "ArrowRight") {
      const right = key === "ArrowRight";
      if (pages.isPaged()) {
        // The key turns toward its side: in right to left, the left key is next.
        const forward = right !== (effective().direction === "rtl");
        const turned = forward ? pages.next() : pages.prev();
        if (!turned && forward && atEnd) nextChapter();
      } else if (right) nextChapter();
      else prevChapter();
    } else if (key === "[") prevChapter();
    else if (key === "]") nextChapter();
    else if (key === "m") picker.open();
    else if (key === "s") settings.open();
    else if (key === "f") immersive.toggleFull();
    else return;
    e.preventDefault();
  });

  return { prepare, openChapter, leave };
}
