import { icon } from "../icons/icons.js";
import { aborted } from "../api/http.js";
import { navigate, paths, routeSignal, setPath } from "../routing/router.js";
import { busy } from "../ui/busy.js";
import { confirm } from "../ui/confirm.js";
import { popover } from "../ui/popover.js";
import { $, el } from "../ui/dom.js";
import { emptyState, errorState } from "../ui/empty.js";
import { done, loading } from "../ui/skeleton.js";
import { toast } from "../ui/toast.js";
import { filterChapters, publisher, startIndex } from "./chapters.js";
import { languageName, otherLanguages } from "./languages.js";
import { chapterText, cover, mangaRow, STATUSES } from "./ui.js";

const ROW_CHUNK = 100; // chapter rows built at a time (A-14)
const REC_PAGE = 6;     // recommendations per page (C-37)

export function chapterLabel(ch) {
  return ch.chapter ? "Ch. " + ch.chapter : "Oneshot";
}

// The manga page. Anyone can open it and see the chapter list; reading,
// the library and chat ask a guest to log in first and then carry on
// (requireLogin, or the reader route), so nobody has to find the button again.
export function bindMangaDetail({ manga, library, session, requireLogin, discuss, reader, showPage, showNotFound }) {
  let m = null;          // the manga on screen
  let chapters = [];     // loaded chapters, in reading order
  let total = 0;
  let loadedFor = "";    // manga id + language the chapter list belongs to
  let newestFirst = false;
  let rowLimit = ROW_CHUNK; // chapter rows built so far (A-14)
  let languages = null;  // languages MangaDex has this title in; null if unknown
  let readableOnly = false; // hide chapters that are only on the publisher's site
  const lang = $("#reader-lang");
  for (const o of lang.options) o.dataset.name = o.textContent;
  const langLabel = (code = lang.value) => [...lang.options].find((o) => o.value === code)?.dataset.name || code;
  try { lang.value = localStorage.getItem("mh_reader_lang") || "en"; } catch { /* storage blocked */ }

  // openManga loads and shows a title. wanted says whether the page still
  // wants it once the request returns (the route may have changed).
  // A different title shows skeletons at once; a refresh of the same title
  // keeps what is on screen until the new data is in.
  //
  // start (from a ?start=1 link: Continue reading, Start reading on Home)
  // goes on to the next chapter once the chapter list is in. The flag is
  // dropped from the URL first, so Back from the reader skips this page.
  let pendingStart = null; // manga id waiting to start reading
  async function openManga(id, wanted = () => true, { start = false } = {}) {
    if (start) { pendingStart = id; setPath(paths.manga(id)); }
    const switched = !m || m.id !== id;
    if (switched) showLoading();
    let data;
    try { data = await manga.get(id, { signal: routeSignal() }); } catch (err) {
      if (aborted(err) || !wanted()) return;
      if (err.status === 404) return showNotFound("There is no manga with this id. It may have been removed from the catalogue.");
      if (!switched) return toast(err.message, "error");
      return showFailure(err, () => openManga(id, wanted));
    }
    if (!wanted()) return;
    m = data;
    showPage();
    document.title = m.title + " · MangaHub";
    renderHead();
    renderAbout();
    if (loadedFor !== m.id + "|" + lang.value) loadChapters(0);
    else { renderChapters(); maybeStart(); }
    if (switched) loadRecommended();
  }

  function showLoading() {
    m = null;
    loadedFor = "";
    readableOnly = false;
    $("#ch-readable").setAttribute("aria-pressed", "false");
    showPage();
    document.title = "MangaHub";
    $("#ch-count").textContent = "";
    $("#reader-more").hidden = true;
    $("#manga-about").replaceChildren();
    loading($("#manga-head"), "head", 1);
    loading($("#reader-list"), "row", 8);
    loading($("#rec-list"), "rec", 4);
  }

  // A failed load replaces the whole page with one message.
  function showFailure(err, retry) {
    for (const id of ["#manga-head", "#reader-list", "#rec-list"]) { done($(id)); $(id).replaceChildren(); }
    $("#manga-head").replaceChildren(errorState("Could not load this manga", err, retry));
  }

  // ---------- head: cover, tags, title, actions ----------
  function renderHead() {
    const mine = m.my_entry;
    const actions = el("div", { class: "manga-actions" },
      el("button", { class: "primary pill-btn start", type: "button", onclick: () => startReading() },
        icon("book"), el("span", { text: mine && mine.current_chapter > 0 ? "Continue ch. " + (mine.current_chapter + 1) : "Start reading" })),
      statusMenu(mine),
      el("button", { class: "round", type: "button", "aria-label": "Discuss " + m.title + " in chat", title: "Discuss in chat", onclick: () =>
        requireLogin("Sign in to chat about " + m.title + ".", () => discuss(m.id)) }, icon("chat")),
      session.user && session.user.role === "admin" && m.status !== "completed"
        ? el("button", { class: "round", type: "button", "aria-label": "Release next chapter", title: "Release next chapter (admin)", onclick: release }, icon("bolt"))
        : null);

    done($("#manga-head"));
    $("#manga-head").replaceChildren(
      el("div", { class: "manga-cover" }, cover(m)),
      el("div", { class: "manga-info" },
        el("div", { class: "tags" },
          el("a", { class: "chip status " + m.status, href: "#" + paths.browse({ status: m.status }), text: m.status }),
          ...m.genres.map((g) => el("a", { class: "chip", href: "#" + paths.browse({ genre: g }), text: g }))),
        el("h1", { text: m.title }),
        el("p", { class: "manga-meta" },
          el("span", { text: m.author }),
          el("span", { class: "mono", text: (m.total_chapters || "?") + " chapters" }),
          mine ? el("span", { class: "mono", text: "read " + chapterText(mine.current_chapter, mine.total_chapters) }) : null),
        actions));
  }

  // ---------- about: the description ----------
  function renderAbout() {
    const desc = el("p", { class: "desc clamp", text: m.description });
    const more = el("button", { class: "link", type: "button", text: "Show more", onclick: () => {
      const open = desc.classList.toggle("clamp");
      more.textContent = open ? "Show more" : "Show less";
    } });
    const parts = [desc, more];
    $("#manga-about").replaceChildren(...parts);
    // Hide "Show more" when the text already fits in the clamp.
    requestAnimationFrame(() => { more.hidden = desc.scrollHeight <= desc.clientHeight + 1; });
  }

  // Removing asks first (C-27), then offers Undo (C-23), which puts the
  // entry back with its status, progress and rating.
  async function removeFromLibrary(button) {
    const title = m.title, id = m.id, entry = { ...m.my_entry };
    const ok = await confirm({
      title: "Remove " + title + " from your library?",
      text: "Your progress (" + chapterText(entry.current_chapter, entry.total_chapters) + ") and rating are removed too.",
      confirmLabel: "Remove", danger: true,
    });
    if (!ok) return;
    await busy(button, async () => {
      try { await library.remove(id); } catch (err) { return toast(err.message, "error"); }
      toast("Removed " + title + " from your library", "", { action: { label: "Undo", run: () => restore(id, entry) } });
      await openManga(id);
    });
  }

  async function restore(id, entry) {
    try {
      await library.add(id, entry.status);
      await library.update(id, { current_chapter: entry.current_chapter, status: entry.status, rating: entry.rating || 0 });
      toast("Put back in your library");
    } catch (err) { toast(err.message, "error"); }
    if (m?.id === id) openManga(id);
  }

  // C-33: the Bookmark button opens a status list. Two clicks put the title
  // on a shelf or move it; Remove asks first. Chapter progress comes from
  // the reader.
  let menuSeq = 0;
  function statusMenu(mine) {
    const panelId = "status-panel-" + ++menuSeq;
    const label = mine ? STATUSES.find(([v]) => v === mine.status)?.[1] || mine.status : "Bookmark";
    const button = el("button", { class: "pill-btn status-btn" + (mine ? " saved" : ""), type: "button", "aria-haspopup": "true" },
      icon("bookmark"), el("span", { text: label }), icon("chevron-down", "chev"));
    const panel = el("div", { id: panelId, class: "menu-panel status-panel" },
      el("p", { class: "menu-title", text: mine ? "Move to" : "Add to library" }),
      ...STATUSES.map(([value, text]) => el("button", {
        class: "menu-item", type: "button", "data-close": "",
        ...(mine?.status === value ? { "aria-current": "true" } : {}),
        onclick: () => setStatus(value, button),
      }, el("span", { text }), mine?.status === value ? icon("check") : null)),
      mine ? el("hr") : null,
      mine ? el("button", { class: "menu-item danger-text", type: "button", "data-close": "", text: "Remove from library", onclick: () => removeFromLibrary(button) }) : null);
    popover(button, panel);
    return el("div", { class: "menu-wrap" }, button, panel);
  }

  function setStatus(status, button) {
    const mine = m.my_entry;
    if (mine?.status === status) return;
    const title = m.title;
    requireLogin("Sign in to add " + title + " to your library.", () => busy(button, async () => {
      try {
        if (m.my_entry) await library.update(m.id, { status });
        else await library.add(m.id, status);
        toast((mine ? "Moved " + title + " to " : "Added " + title + " to ") + STATUSES.find(([v]) => v === status)[1]);
      } catch (err) { toast(err.message, "error"); }
      await openManga(m.id);
    }));
  }

  function release(e) {
    return busy(e.currentTarget, async () => {
      try {
        const r = await manga.release(m.id);
        toast(r.title + " chapter " + r.total_chapters + " released; followers notified over UDP");
        await openManga(m.id);
      } catch (err) { toast(err.message, "error"); }
    });
  }

  // ---------- chapters ----------
  async function loadChapters(offset) {
    const list = $("#reader-list");
    const forId = m.id + "|" + lang.value;
    const more = $("#reader-more");
    if (offset === 0) {
      chapters = [];
      total = 0;
      loadedFor = "";
      languages = null;
      markLanguages();
      $("#ch-count").textContent = "";
      more.hidden = true;
      loading(list, "row", 8);
    }
    const stale = () => !m || forId !== m.id + "|" + lang.value;
    let data;
    try {
      data = await (offset === 0 ? reader.chapters(m.id, lang.value, offset, { signal: routeSignal() }) : busy(more, () => reader.chapters(m.id, lang.value, offset)));
    } catch (err) {
      if (aborted(err) || stale()) return;
      if (offset === 0) pendingStart = null;
      if (offset > 0) return toast(err.message, "error", { action: { label: "Try again", run: () => loadChapters(offset) } });
      done(list);
      list.replaceChildren(err.status === 404
        ? emptyState({ title: "Not on MangaDex", text: m.title + " is not on MangaDex, so its chapters cannot be read here." })
        : errorState("MangaDex did not answer", err, () => loadChapters(0)));
      return;
    }
    if (stale()) return; // the page moved on while this loaded
    done(list);
    loadedFor = forId;
    if (offset === 0) { languages = Array.isArray(data.languages) ? data.languages : null; markLanguages(); }
    const page = data.chapters;
    total = page.total;
    chapters = chapters.concat(page.items);
    rowLimit = offset === 0 ? ROW_CHUNK : rowLimit + page.items.length;
    $("#reader-more").onclick = () => loadChapters(page.offset + page.limit);
    $("#reader-more").dataset.end = String(page.offset + page.limit >= total);
    renderChapters();
    maybeStart();
  }

  // markLanguages marks the languages MangaDex has no chapters in, so the
  // menu shows what exists before anyone picks it.
  function markLanguages() {
    for (const o of lang.options) {
      const has = !languages || languages.includes(o.value);
      o.textContent = o.dataset.name + (has ? "" : " (none)");
      o.disabled = !has && o.value !== lang.value;
    }
  }

  // Every upload MangaDex has is a row, official releases included; MangaDex
  // may hold several uploads of one chapter (two groups, or a fan and an
  // official release).
  function renderChapters() {
    const list = $("#reader-list");
    $("#ch-count").textContent = total ? total + " in " + langLabel() : "";
    $("#reader-more").hidden = !chapters.length || $("#reader-more").dataset.end === "true";
    if (!loadedFor) return;
    const filter = $("#ch-readable");
    filter.hidden = !readableOnly && chapters.every((ch) => !ch.external_url);
    if (!chapters.length) {
      list.replaceChildren(noChapters());
      return;
    }
    const find = $("#ch-find").value.trim();
    let rows = filterChapters(chapters, { find, newestFirst });
    if (readableOnly) rows = rows.filter(([ch]) => !ch.external_url);
    // A-14: at most rowLimit rows are built; "Show more" adds the next 100.
    const shown = rows.slice(0, rowLimit);
    const rest = rows.length - shown.length;
    if (rows.length) {
      list.replaceChildren(...shown.map(([ch]) => chapterRow(ch)), ...(rest > 0 ? [showMoreRows(rest)] : []));
    } else if (find) {
      list.replaceChildren(emptyState({ title: "No chapter " + find, text: "No loaded chapter starts with " + find + ".",
        action: { label: "Clear search", run: () => { $("#ch-find").value = ""; renderChapters(); } } }));
    } else {
      list.replaceChildren(emptyState({ title: "No chapters readable here",
        text: "Every loaded chapter is an official release on the publisher's site.",
        action: { label: "Show all chapters", run: () => setReadableOnly(false) } }));
    }
  }

  // noChapters explains an empty list with what MangaDex does have: a
  // language this site offers (checked by the server) gets a button; the
  // others are named as MangaDex lists them, unchecked.
  function noChapters() {
    const offered = [...lang.options].map((o) => o.value);
    const other = otherLanguages(languages, offered, lang.value);
    const names = other.elsewhere.map(languageName);
    const listed = names.length > 6 ? names.slice(0, 6).join(", ") + " and " + (names.length - 6) + " more" : names.join(", ");
    let text;
    if (languages && !languages.length) {
      text = "MangaDex has no chapters of this title in any language. Licensed series are often removed from MangaDex.";
    } else if (other.offered.length) {
      text = "MangaDex has this title in " + other.offered.map((c) => langLabel(c)).join(" and ") + "." +
        (names.length ? " MangaDex also lists it in " + listed + ", which this site does not offer." : "");
    } else if (names.length) {
      text = "MangaDex lists this title only in languages this site does not offer: " + listed + ".";
    } else {
      text = "MangaDex has none for this title. Licensed series are often removed from MangaDex. Try another language.";
    }
    const to = other.offered[0];
    return emptyState({ title: "No " + langLabel() + " chapters", text,
      action: to ? { label: "Show " + langLabel(to) + " chapters", run: () => { lang.value = to; lang.onchange(); } } : null });
  }

  function setReadableOnly(on) {
    readableOnly = on;
    $("#ch-readable").setAttribute("aria-pressed", String(on));
    rowLimit = ROW_CHUNK;
    renderChapters();
  }

  function showMoreRows(rest) {
    return el("button", { class: "pill-btn ch-show-more", type: "button",
      text: "Show " + Math.min(ROW_CHUNK, rest) + " more of " + rest,
      onclick: (e) => {
        const at = rowLimit;
        rowLimit += ROW_CHUNK;
        renderChapters();
        // Keep the keyboard where the new rows start.
        $("#reader-list").children[at]?.focus();
        e.preventDefault();
      } });
  }

  function chapterRow(ch) {
    const done = m.my_entry && Number(ch.chapter) <= m.my_entry.current_chapter;
    const text = el("span", { class: "ch-text" },
      el("span", { class: "ch-name", text: chapterLabel(ch) }),
      ch.volume ? el("span", { class: "ch-vol mono", text: "Vol. " + ch.volume }) : null,
      ch.title ? el("span", { class: "ch-title", text: ch.title }) : null);
    if (ch.external_url) {
      // Officially licensed chapters live on the publisher's site: MangaDex
      // has only the link, no pages to show here.
      const site = publisher(ch.external_url);
      return el("a", { class: "ch-row official", href: ch.external_url, target: "_blank", rel: "noopener noreferrer", title: "Official release on " + site },
        text, el("span", { class: "ch-group official" },
          el("span", { class: "ch-site" }, el("span", { class: "ch-on", text: "Read on " }), site),
          icon("external"), el("span", { class: "sr-only", text: " (opens in a new tab)" })));
    }
    return el("a", { class: "ch-row" + (done ? " read" : ""), href: "#" + paths.read(m.id, ch.id) },
      text, el("span", { class: "ch-group", text: ch.group || "Unknown group" }));
  }

  // The reader route asks a guest to sign in, naming the chapter.
  function openChapter(i, opts) {
    navigate(paths.read(m.id, chapters[i].id), opts);
  }

  function maybeStart() {
    if (pendingStart !== m?.id || !loadedFor) return;
    pendingStart = null;
    startReading({ replace: true });
  }

  function startReading(opts) {
    const i = startIndex(chapters, m.my_entry?.current_chapter || 0);
    if (i < 0) {
      toast(chapters.length ? "These chapters are only on the official site." : "No chapters to read in this language.", "error");
      return;
    }
    openChapter(i, opts);
  }

  // ---------- recommended (C-37) ----------
  // Titles that share the most genres with this one, without the ones the
  // member already has. The arrows page through them six at a time.
  let recOffset = 0;
  async function loadRecommended(offset = 0) {
    const box = $("#rec-list");
    const forId = m.id;
    recOffset = offset;
    if (!box.hasAttribute("aria-busy")) loading(box, "rec", 4);
    try {
      const data = await manga.related(m.id, { limit: REC_PAGE, offset });
      if (forId !== m?.id || recOffset !== offset) return;
      done(box);
      box.replaceChildren(...data.items.map((x) => mangaRow(x)));
      const pages = Math.ceil(data.total / REC_PAGE);
      $("#rec-arrows").hidden = pages < 2;
      $("#rec-prev").disabled = offset === 0;
      $("#rec-next").disabled = offset + REC_PAGE >= data.total;
      // A button that just became disabled loses focus; hand it to the other.
      if (document.activeElement?.disabled) $(document.activeElement.id === "rec-next" ? "#rec-prev" : "#rec-next").focus();
      if (!data.items.length) box.replaceChildren(el("p", { class: "muted", text: "No similar titles yet." }));
    } catch {
      // Recommendations are optional: a failure leaves the side column empty.
      if (forId === m?.id) { done(box); box.replaceChildren(); $("#rec-arrows").hidden = true; }
    }
  }
  $("#rec-prev").onclick = () => loadRecommended(Math.max(0, recOffset - REC_PAGE));
  $("#rec-next").onclick = () => loadRecommended(recOffset + REC_PAGE);

  $("#ch-readable").onclick = () => setReadableOnly(!readableOnly);
  lang.onchange = () => {
    try { localStorage.setItem("mh_reader_lang", lang.value); } catch { /* storage blocked */ }
    if (m) loadChapters(0);
  };
  $("#ch-find").oninput = () => { rowLimit = ROW_CHUNK; renderChapters(); };
  $("#ch-sort").onclick = () => {
    newestFirst = !newestFirst;
    $("#ch-sort").classList.toggle("flip", newestFirst);
    $("#ch-sort").setAttribute("aria-label", newestFirst ? "Oldest first" : "Newest first");
    rowLimit = ROW_CHUNK;
    renderChapters();
  };

  return {
    open: openManga,
    current: () => m,
    // chaptersOf gives the loaded chapter list if it belongs to manga id.
    chaptersOf: (id) => (loadedFor.startsWith(id + "|") ? chapters : []),
    // totalOf gives the server's chapter count for that list (0 if unknown).
    totalOf: (id) => (loadedFor.startsWith(id + "|") ? total : 0),
    lang: () => lang.value,
    langName: () => langLabel(),
  };
}
