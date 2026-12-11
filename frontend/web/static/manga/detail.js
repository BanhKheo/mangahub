import { $, el, toast } from "../ui.js";
import { chapterText, cover, STATUSES } from "./ui.js";

const icon = (d) => {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.innerHTML = d; // fixed path data written here, never user text
  return svg;
};
const ICONS = {
  book: '<path d="M4 5a2 2 0 0 1 2-2h5v17H6a2 2 0 0 0-2 2z"/><path d="M20 5a2 2 0 0 0-2-2h-5v17h5a2 2 0 0 1 2 2z"/>',
  bookmark: '<path d="M6 3h12v18l-6-4-6 4z"/>',
  chat: '<path d="M21 12a8 8 0 0 1-11.6 7.1L4 20l1-4.6A8 8 0 1 1 21 12z"/>',
  bolt: '<path d="M13 2 4 14h7l-1 8 9-12h-7z"/>',
};

function chapterLabel(ch) {
  return ch.chapter ? "Ch. " + ch.chapter : "Oneshot";
}

// The manga page. Anyone can open it and see the chapter list; reading,
// the library and chat ask a guest to log in first and then carry on
// (requireLogin), so nobody has to find the button again.
export function bindMangaDetail({ manga, library, session, requireLogin, discuss, read, reader, showPage }) {
  let m = null;          // the manga on screen
  let chapters = [];     // loaded chapters, in reading order
  let total = 0;
  let loadedFor = "";    // manga id + language the chapter list belongs to
  let newestFirst = false;
  const lang = $("#reader-lang");
  try { lang.value = localStorage.getItem("mh_reader_lang") || "en"; } catch { /* storage blocked */ }

  async function openManga(id) {
    let data;
    try { data = await manga.get(id); } catch (err) { return toast(err.message, "error"); }
    const switched = !m || m.id !== data.id;
    m = data;
    showPage();
    if (switched) window.scrollTo({ top: 0 });
    renderHead();
    renderAbout();
    if (loadedFor !== m.id + "|" + lang.value) loadChapters(0);
    else renderChapters();
    if (switched) loadRecommended();
  }

  // ---------- head: cover, tags, title, actions ----------
  function renderHead() {
    const mine = m.my_entry;
    const actions = el("div", { class: "manga-actions" },
      el("button", { class: "primary pill-btn start", type: "button", onclick: startReading },
        icon(ICONS.book), el("span", { text: mine && mine.current_chapter > 0 ? "Continue ch. " + (mine.current_chapter + 1) : "Start reading" })),
      mine
        ? el("span", { class: "in-lib" }, icon(ICONS.bookmark), el("span", { text: "In library · " + mine.status.replaceAll("_", " ") }))
        : el("button", { class: "pill-btn", type: "button", onclick: bookmark }, icon(ICONS.bookmark), el("span", { text: "Bookmark" })),
      el("button", { class: "round", type: "button", "aria-label": "Discuss " + m.title + " in chat", title: "Discuss in chat", onclick: () =>
        requireLogin("Sign in to chat about " + m.title + ".", () => discuss(m.id)) }, icon(ICONS.chat)),
      session.user && session.user.role === "admin" && m.status !== "completed"
        ? el("button", { class: "round", type: "button", "aria-label": "Release next chapter", title: "Release next chapter (admin)", onclick: release }, icon(ICONS.bolt))
        : null);

    $("#manga-head").replaceChildren(
      el("div", { class: "manga-cover" }, cover(m)),
      el("div", { class: "manga-info" },
        el("div", { class: "tags" },
          el("span", { class: "chip status " + m.status, text: m.status }),
          ...m.genres.map((g) => el("span", { class: "chip", text: g }))),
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
        el("button", { class: "primary pill-btn", type: "button", text: "Save", onclick: async () => {
          try {
            await library.update(m.id, { current_chapter: Number(chapterInput.value), status: statusSelect.value });
            toast("Progress saved and synced");
            openManga(m.id);
          } catch (err) { toast(err.message, "error"); }
        } }),
        el("button", { class: "pill-btn ghost", type: "button", text: "Remove from library", onclick: async () => {
          try { await library.remove(m.id); toast("Removed from library"); openManga(m.id); } catch (err) { toast(err.message, "error"); }
        } })));
    }
    $("#manga-about").replaceChildren(...parts);
    // Hide "Show more" when the text already fits in the clamp.
    requestAnimationFrame(() => { more.hidden = desc.scrollHeight <= desc.clientHeight + 1; });
  }

  function bookmark() {
    requireLogin("Sign in to add " + m.title + " to your library.", async () => {
      try { await library.add(m.id, "plan_to_read"); toast("Added to your library"); } catch (err) { toast(err.message, "error"); }
      openManga(m.id);
    });
  }

  async function release() {
    try {
      const r = await manga.release(m.id);
      toast(r.title + " chapter " + r.total_chapters + " released; followers notified over UDP");
      openManga(m.id);
    } catch (err) { toast(err.message, "error"); }
  }

  // ---------- chapters ----------
  async function loadChapters(offset) {
    const list = $("#reader-list");
    const forId = m.id + "|" + lang.value;
    if (offset === 0) {
      chapters = [];
      total = 0;
      loadedFor = "";
      $("#ch-count").textContent = "";
      list.replaceChildren(el("p", { class: "empty", text: "Loading chapters from MangaDex..." }));
    }
    $("#reader-more").hidden = true;
    let data;
    try {
      data = await reader.chapters(m.id, lang.value, offset);
    } catch (err) {
      if (forId !== m.id + "|" + lang.value) return;
      list.replaceChildren(el("p", { class: "empty", text: err.status === 404
        ? m.title + " is not on MangaDex, so its chapters cannot be read here."
        : err.message }));
      return;
    }
    if (forId !== m.id + "|" + lang.value) return; // the page moved on while this loaded
    loadedFor = forId;
    const page = data.chapters;
    total = page.total;
    chapters = chapters.concat(page.items);
    $("#reader-more").onclick = () => loadChapters(page.offset + page.limit);
    $("#reader-more").dataset.end = String(page.offset + page.limit >= total);
    renderChapters();
  }

  function renderChapters() {
    const list = $("#reader-list");
    $("#ch-count").textContent = total ? total + " in " + lang.selectedOptions[0].text : "";
    $("#reader-more").hidden = !chapters.length || $("#reader-more").dataset.end === "true";
    if (!loadedFor) return;
    if (!chapters.length) {
      list.replaceChildren(el("p", { class: "empty", text: "MangaDex has no " + lang.selectedOptions[0].text +
        " chapters for this title. Licensed series are often removed from MangaDex. Try another language." }));
      return;
    }
    const find = $("#ch-find").value.trim();
    let rows = chapters.map((ch, i) => [ch, i]);
    if (find) rows = rows.filter(([ch]) => (ch.chapter || "").startsWith(find));
    if (newestFirst) rows.reverse();
    list.replaceChildren(...(rows.length
      ? rows.map(([ch, i]) => chapterRow(ch, i))
      : [el("p", { class: "empty", text: "No loaded chapter starts with " + find + "." })]));
  }

  function chapterRow(ch, i) {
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
    return el("button", { class: "ch-row" + (done ? " read" : ""), type: "button", onclick: () => openChapter(i) },
      text, el("span", { class: "ch-group", text: ch.group || "Unknown group" }));
  }

  function openChapter(i) {
    const ch = chapters[i];
    requireLogin("Sign in to read " + m.title + " " + chapterLabel(ch).toLowerCase() + ".", async () => {
      // After a login the library entry may exist now; fetch it again.
      if (!m.my_entry) m = await manga.get(m.id).catch(() => m);
      read(m, m.my_entry, chapters, i);
    });
  }

  function startReading() {
    const readable = (ch) => !ch.external_url;
    const next = m.my_entry ? m.my_entry.current_chapter + 1 : 0;
    let i = chapters.findIndex((ch) => readable(ch) && Number(ch.chapter) >= next);
    if (i < 0) i = chapters.findIndex(readable);
    if (i < 0) {
      toast(chapters.length ? "These chapters are only on the official site." : "No chapters to read in this language.", "error");
      return;
    }
    openChapter(i);
  }

  // ---------- recommended: other titles in the first genre ----------
  async function loadRecommended() {
    const box = $("#rec-list");
    const forId = m.id;
    box.replaceChildren();
    try {
      const data = await manga.search({ genre: m.genres[0] || "", limit: 8, offset: 0 });
      if (forId !== m.id) return;
      const items = data.items.filter((x) => x.id !== m.id).slice(0, 6);
      box.replaceChildren(...items.map((x) =>
        el("button", { class: "rec", type: "button", onclick: () => openManga(x.id) },
          el("span", { class: "rec-cover" }, cover(x)),
          el("span", { class: "rec-text" },
            el("span", { class: "rec-title", text: x.title }),
            el("span", { class: "rec-sub mono", text: (x.genres[0] || "Manga") + " · Ch. " + (x.total_chapters || "?") })))));
    } catch { /* recommendations are optional */ }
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

  return { open: openManga, refresh: () => m && openManga(m.id), current: () => m };
}
