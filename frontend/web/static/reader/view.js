import { $, el, toast } from "../ui.js";

// The reader page: one chapter's pages. The chapter list lives on the manga
// page, which hands over the loaded chapters so Previous / Next work.
// Pages come from MangaDex through the API server, and every chapter credits
// its scanlation group and MangaDex.
export function bindReader({ api, library, onBack }) {
  let manga = null;    // the MangaHub manga being read
  let mine = null;     // the user's library entry for it, if any
  let chapters = [];   // the manga page's loaded chapters, in reading order
  let current = -1;    // index in chapters of the open chapter

  function label(ch) {
    let s = ch.chapter ? "Chapter " + ch.chapter : "Oneshot";
    if (ch.volume) s = "Vol. " + ch.volume + ", " + s;
    return s;
  }

  function open(m, entry, list, i) {
    manga = m;
    mine = entry || null;
    chapters = list;
    $("#reader-title").textContent = m.title;
    openChapter(i);
  }

  async function openChapter(i) {
    current = i;
    const ch = chapters[i];
    $("#reader-chapter-name").textContent = label(ch) + (ch.title ? ": " + ch.title : "");
    $("#reader-credit").replaceChildren(
      "Translated by " + (ch.group || "an unknown group") + ". Hosted on MangaDex. ",
      el("a", { href: "https://mangadex.org/chapter/" + ch.id, target: "_blank", rel: "noopener", text: "Open on MangaDex" }));
    updateNav();
    const pages = $("#reader-pages");
    pages.replaceChildren(el("p", { class: "empty", text: "Loading pages..." }));
    window.scrollTo({ top: 0 });

    let data;
    try { data = await api.chapter(ch.id); } catch (err) {
      if (current === i) pages.replaceChildren(el("p", { class: "empty", text: err.message }));
      return;
    }
    if (current !== i) return; // the reader moved on while this loaded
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

  for (const b of document.querySelectorAll(".reader-prev")) b.onclick = () => { const i = step(-1); if (i >= 0) openChapter(i); };
  for (const b of document.querySelectorAll(".reader-next")) b.onclick = () => { const i = step(1); if (i >= 0) openChapter(i); };
  $("#reader-back").onclick = () => onBack();
  $("#reader-mark").onclick = async () => {
    const num = Math.floor(Number(chapters[current].chapter));
    try {
      await library.update(manga.id, { current_chapter: num });
      mine = { ...mine, current_chapter: num };
      toast("Chapter " + num + " saved as read");
    } catch (err) { toast(err.message, "error"); }
  };
  document.addEventListener("keydown", (e) => {
    if ($("#page-reader").hidden || e.target.matches("input, select, textarea")) return;
    if (e.key === "ArrowLeft") $(".reader-prev").click();
    if (e.key === "ArrowRight") $(".reader-next").click();
  });

  return { open, chapters: api.chapters };
}
