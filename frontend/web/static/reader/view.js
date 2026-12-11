import { navigate, paths } from "../routing/router.js";
import { busy } from "../ui/busy.js";
import { $, el } from "../ui/dom.js";
import { errorState } from "../ui/empty.js";
import { done, loading } from "../ui/skeleton.js";
import { toast } from "../ui/toast.js";

const MAX_LIST_PAGES = 10; // how far to page through a chapter list for a shared link

// The reader page: one chapter's pages, at #/read/:mangaId/:chapterId. It
// reuses the chapter list the manga page loaded, so Previous / Next work; a
// shared link loads the list itself.
// Pages come from MangaDex through the API server, and every chapter credits
// its scanlation group and MangaDex.
export function bindReader({ api, manga: mangaApi, library }) {
  let manga = null;    // the MangaHub manga being read
  let mine = null;     // the user's library entry for it, if any
  let chapters = [];   // the manga page's loaded chapters, in reading order
  let current = -1;    // index in chapters of the open chapter

  function label(ch) {
    let s = ch.chapter ? "Chapter " + ch.chapter : "Oneshot";
    if (ch.volume) s = "Vol. " + ch.volume + ", " + s;
    return s;
  }

  const indexOf = (chapterId) => chapters.findIndex((c) => c.id === chapterId);

  // prepare makes sure the reader holds manga id and a chapter list with
  // chapterId in it. It reports whether the chapter was found.
  async function prepare(id, chapterId, { lang, loaded }) {
    if (manga?.id === id && indexOf(chapterId) >= 0) return true;
    const m = await mangaApi.get(id);
    let list = loaded;
    if (!list.some((c) => c.id === chapterId)) list = await findList(id, lang, chapterId);
    if (!list) return false;
    manga = m;
    mine = m.my_entry || null;
    chapters = list;
    $("#reader-title").textContent = m.title;
    $("#reader-back").href = "#" + paths.manga(m.id);
    return true;
  }

  // findList pages through the chapter list until chapterId turns up.
  async function findList(id, lang, chapterId) {
    let list = [];
    for (let n = 0, offset = 0; n < MAX_LIST_PAGES; n++) {
      const page = (await api.chapters(id, lang, offset)).chapters;
      list = list.concat(page.items);
      if (page.items.some((c) => c.id === chapterId)) return list;
      offset = page.offset + page.limit;
      if (offset >= page.total) break;
    }
    return null;
  }

  // Previous / Next replace the history entry, so Back leaves the reader.
  function go(i) {
    navigate(paths.read(manga.id, chapters[i].id), { replace: true });
  }

  function openChapter(chapterId) {
    show(indexOf(chapterId));
  }

  async function show(i) {
    current = i;
    const ch = chapters[i];
    document.title = label(ch) + " · " + manga.title + " · MangaHub";
    $("#reader-chapter-name").textContent = label(ch) + (ch.title ? ": " + ch.title : "");
    $("#reader-credit").replaceChildren(
      "Translated by " + (ch.group || "an unknown group") + ". Hosted on MangaDex. ",
      el("a", { href: "https://mangadex.org/chapter/" + ch.id, target: "_blank", rel: "noopener", text: "Open on MangaDex" }));
    updateNav();
    const pages = $("#reader-pages");
    loading(pages, "page", 3);

    let data;
    try { data = await api.chapter(ch.id); } catch (err) {
      if (chapters[current] !== ch) return;
      done(pages);
      pages.replaceChildren(errorState("Could not load this chapter", err, () => show(i)));
      return;
    }
    if (chapters[current] !== ch) return; // the reader moved on while this loaded
    done(pages);
    pages.replaceChildren(...data.pages.map((src, n) => pageImage(src, n)));
  }

  function pageImage(src, n) {
    const img = el("img", { src, alt: "Page " + (n + 1), loading: n < 3 ? "eager" : "lazy", decoding: "async" });
    img.addEventListener("error", () => {
      const retry = el("button", { type: "button", class: "pill-btn", text: "Load page " + (n + 1) + " again", onclick: () => {
        box.replaceWith(pageImage(src + "?retry=" + Date.now(), n));
      } });
      const box = el("div", { class: "page-failed" }, el("span", { text: "Page " + (n + 1) + " did not load." }), retry);
      img.replaceWith(box);
    }, { once: true });
    return img;
  }

  function readable(i) {
    return i >= 0 && i < chapters.length && !chapters[i].external_url;
  }
  function step(dir) {
    let i = current + dir;
    while (i >= 0 && i < chapters.length && !readable(i)) i += dir;
    return readable(i) ? i : -1;
  }

  function updateNav() {
    const prev = step(-1), next = step(1);
    for (const b of document.querySelectorAll(".reader-prev")) b.disabled = prev < 0;
    for (const b of document.querySelectorAll(".reader-next")) b.disabled = next < 0;
    const num = Math.floor(Number(chapters[current].chapter));
    const mark = $("#reader-mark");
    mark.hidden = !mine || !(num > 0);
    mark.textContent = "Mark chapter " + num + " as read";
  }

  for (const b of document.querySelectorAll(".reader-prev")) b.onclick = () => { const i = step(-1); if (i >= 0) go(i); };
  for (const b of document.querySelectorAll(".reader-next")) b.onclick = () => { const i = step(1); if (i >= 0) go(i); };
  $("#reader-mark").onclick = (e) => busy(e.currentTarget, async () => {
    const num = Math.floor(Number(chapters[current].chapter));
    try {
      await library.update(manga.id, { current_chapter: num });
      mine = { ...mine, current_chapter: num };
      toast("Chapter " + num + " saved as read");
    } catch (err) { toast(err.message, "error"); }
  });
  document.addEventListener("keydown", (e) => {
    if ($("#page-reader").hidden || e.target.matches("input, select, textarea")) return;
    if (e.key === "ArrowLeft") $(".reader-prev").click();
    if (e.key === "ArrowRight") $(".reader-next").click();
  });

  return { prepare, openChapter };
}
