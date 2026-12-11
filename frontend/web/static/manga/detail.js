import { icon } from "../icons/icons.js";
import { navigate, paths, setPath } from "../routing/router.js";
import { busy } from "../ui/busy.js";
import { confirm } from "../ui/confirm.js";
import { $, el } from "../ui/dom.js";
import { emptyState, errorState } from "../ui/empty.js";
import { done, loading } from "../ui/skeleton.js";
import { toast } from "../ui/toast.js";
import { chapterText, cover, mangaRow, STATUSES } from "./ui.js";

export function chapterLabel(ch) {
  return ch.chapter ? "Ch. " + ch.chapter : "Oneshot";
}

// The manga page. Anyone can open it and see the chapter list; reading,
// the library and chat ask a guest to log in first and then carry on
// (requireLogin, or the reader route), so nobody has to find the button again.
export function bindMangaDetail({ manga, library, session, requireLogin, discuss, reader, showPage }) {
  let m = null;          // the manga on screen
  let chapters = [];     // loaded chapters, in reading order
  let total = 0;
  let loadedFor = "";    // manga id + language the chapter list belongs to
  let newestFirst = false;
  const lang = $("#reader-lang");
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
    try { data = await manga.get(id); } catch (err) {
      if (!wanted()) return;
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
    $("#manga-head").replaceChildren(err.status === 404
      ? emptyState({ title: "Manga not found", text: "This title is not in the catalogue. The link may be wrong or the title was removed.", action: { label: "Browse manga", href: "#/" } })
      : errorState("Could not load this manga", err, retry));
  }

  // ---------- head: cover, tags, title, actions ----------
  function renderHead() {
    const mine = m.my_entry;
    const actions = el("div", { class: "manga-actions" },
      el("button", { class: "primary pill-btn start", type: "button", onclick: () => startReading() },
        icon("book"), el("span", { text: mine && mine.current_chapter > 0 ? "Continue ch. " + (mine.current_chapter + 1) : "Start reading" })),
      mine
        ? el("span", { class: "in-lib" }, icon("bookmark"), el("span", { text: "In library · " + mine.status.replaceAll("_", " ") }))
        : el("button", { class: "pill-btn", type: "button", onclick: bookmark }, icon("bookmark"), el("span", { text: "Bookmark" })),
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

  // ---------- about: description and the reader's own progress ----------
  function renderAbout() {
    const mine = m.my_entry;
    const desc = el("p", { class: "desc clamp", text: m.description });
    const more = el("button", { class: "link", type: "button", text: "Show more", onclick: () => {
      const open = desc.classList.toggle("clamp");
      more.textContent = open ? "Show more" : "Show less";
    } });
    const parts = [desc, more];
    if (mine) {
      const chapterInput = el("input", { type: "number", min: 0, value: mine.current_chapter, "aria-label": "Last chapter read" });
      const statusSelect = el("select", { "aria-label": "Status" },
        ...STATUSES.map(([v, label]) => el("option", { value: v, text: label })));
      statusSelect.value = mine.status;
      parts.push(el("div", { class: "progress-box" },
        el("strong", { text: "Your progress" }),
        el("label", { text: "Last chapter read " }, chapterInput),
        statusSelect,
        el("button", { class: "primary pill-btn", type: "button", text: "Save", onclick: (e) => busy(e.currentTarget, async () => {
          try {
            await library.update(m.id, { current_chapter: Number(chapterInput.value), status: statusSelect.value });
            toast("Progress saved and synced");
            await openManga(m.id);
          } catch (err) { toast(err.message, "error"); }
        }) }),
        el("button", { class: "pill-btn danger", type: "button", text: "Remove from library", onclick: (e) => removeFromLibrary(e.currentTarget) })));
    }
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

  function bookmark(e) {
    const button = e.currentTarget;
    requireLogin("Sign in to add " + m.title + " to your library.", () => busy(button, async () => {
      try { await library.add(m.id, "plan_to_read"); toast("Added to your library"); } catch (err) { toast(err.message, "error"); }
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
      $("#ch-count").textContent = "";
      more.hidden = true;
      loading(list, "row", 8);
    }
    const stale = () => !m || forId !== m.id + "|" + lang.value;
    let data;
    try {
      data = await (offset === 0 ? reader.chapters(m.id, lang.value, offset) : busy(more, () => reader.chapters(m.id, lang.value, offset)));
    } catch (err) {
      if (stale()) return;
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
    const page = data.chapters;
    total = page.total;
    chapters = chapters.concat(page.items);
    $("#reader-more").onclick = () => loadChapters(page.offset + page.limit);
    $("#reader-more").dataset.end = String(page.offset + page.limit >= total);
    renderChapters();
    maybeStart();
  }

  function renderChapters() {
    const list = $("#reader-list");
    $("#ch-count").textContent = total ? total + " in " + lang.selectedOptions[0].text : "";
    $("#reader-more").hidden = !chapters.length || $("#reader-more").dataset.end === "true";
    if (!loadedFor) return;
    if (!chapters.length) {
      list.replaceChildren(emptyState({ title: "No " + lang.selectedOptions[0].text + " chapters",
        text: "MangaDex has none for this title. Licensed series are often removed from MangaDex. Try another language." }));
      return;
    }
    const find = $("#ch-find").value.trim();
    let rows = chapters.map((ch, i) => [ch, i]);
    if (find) rows = rows.filter(([ch]) => (ch.chapter || "").startsWith(find));
    if (newestFirst) rows.reverse();
    list.replaceChildren(...(rows.length
      ? rows.map(([ch, i]) => chapterRow(ch, i))
      : [emptyState({ title: "No chapter " + find, text: "No loaded chapter starts with " + find + ".",
          action: { label: "Clear search", run: () => { $("#ch-find").value = ""; renderChapters(); } } })]));
  }

  function chapterRow(ch) {
    const done = m.my_entry && Number(ch.chapter) <= m.my_entry.current_chapter;
    const text = el("span", { class: "ch-text" },
      el("span", { class: "ch-name", text: chapterLabel(ch) }),
      ch.volume ? el("span", { class: "ch-vol mono", text: "Vol. " + ch.volume }) : null,
      ch.title ? el("span", { class: "ch-title", text: ch.title }) : null);
    if (ch.external_url) {
      // Officially licensed chapters live on the publisher's site.
      return el("a", { class: "ch-row", href: ch.external_url, target: "_blank", rel: "noopener" },
        text, el("span", { class: "ch-group official", text: "Official site" }));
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
    const readable = (ch) => !ch.external_url;
    const next = m.my_entry ? m.my_entry.current_chapter + 1 : 0;
    let i = chapters.findIndex((ch) => readable(ch) && Number(ch.chapter) >= next);
    if (i < 0) i = chapters.findIndex(readable);
    if (i < 0) {
      toast(chapters.length ? "These chapters are only on the official site." : "No chapters to read in this language.", "error");
      return;
    }
    openChapter(i, opts);
  }

  // ---------- recommended: other titles in the first genre ----------
  async function loadRecommended() {
    const box = $("#rec-list");
    const forId = m.id;
    if (!box.hasAttribute("aria-busy")) loading(box, "rec", 4);
    try {
      const data = await manga.search({ genre: m.genres[0] || "", limit: 8, offset: 0 });
      if (forId !== m?.id) return;
      done(box);
      const items = data.items.filter((x) => x.id !== m.id).slice(0, 6);
      box.replaceChildren(...items.map((x) => mangaRow(x)));
    } catch {
      // Recommendations are optional: a failure leaves the side column empty.
      if (forId === m?.id) { done(box); box.replaceChildren(); }
    }
  }

  lang.onchange = () => {
    try { localStorage.setItem("mh_reader_lang", lang.value); } catch { /* storage blocked */ }
    if (m) loadChapters(0);
  };
  $("#ch-find").oninput = renderChapters;
  $("#ch-sort").onclick = () => {
    newestFirst = !newestFirst;
    $("#ch-sort").classList.toggle("flip", newestFirst);
    $("#ch-sort").setAttribute("aria-label", newestFirst ? "Oldest first" : "Newest first");
    renderChapters();
  };

  return {
    open: openManga,
    current: () => m,
    // chaptersOf gives the loaded chapter list if it belongs to manga id.
    chaptersOf: (id) => (loadedFor.startsWith(id + "|") ? chapters : []),
    lang: () => lang.value,
    langName: () => lang.selectedOptions[0].text,
  };
}
