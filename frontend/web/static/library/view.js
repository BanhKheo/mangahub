import { $, el, toast } from "../ui.js";
import { chapterText, STATUSES } from "../manga/ui.js";

export function bindLibrary({ library, openManga }) {
  async function loadLibrary() {
    const box = $("#library");
    let data;
    try {
      data = await library.list($("#library-filter").value);
    } catch (err) { return toast(err.message, "error"); }
    if (!data.items.length) {
      box.replaceChildren(el("p", { class: "muted", text: "Your library is empty. Browse manga and add some!" }));
      return;
    }
    const groups = STATUSES.map(([status, label]) => {
      const items = data.items.filter((e) => e.status === status);
      if (!items.length) return null;
      return el("div", { class: "lib-group" },
        el("h2", { text: label + " (" + items.length + ")" }),
        ...items.map(libraryRow));
    });
    box.replaceChildren(...groups.filter(Boolean));
  }

  function libraryRow(e) {
    const chapter = el("input", { type: "number", min: 0, value: e.current_chapter, "aria-label": "Chapter" });
    const rating = el("select", { "aria-label": "Rating" }, el("option", { value: 0, text: "No rating" }),
      ...[10, 9, 8, 7, 6, 5, 4, 3, 2, 1].map((n) => el("option", { value: n, text: n + "/10" })));
    rating.value = e.rating;
    const save = async (body) => {
      try {
        await library.update(e.manga_id, body);
        toast("Saved " + e.manga_title);
        loadLibrary();
      } catch (err) { toast(err.message, "error"); }
    };
    chapter.onchange = () => save({ current_chapter: Number(chapter.value) });
    rating.onchange = () => save({ rating: Number(rating.value) });
    const pct = e.total_chapters > 0 ? Math.min(100, (100 * e.current_chapter) / e.total_chapters) : 0;
    return el("div", { class: "lib-row card" },
      el("div", { class: "t-cell" },
        el("div", { class: "t", text: e.manga_title, onclick: () => openManga(e.manga_id) }),
        el("div", { class: "bar" }, el("div", { style: "width:" + pct + "%" }))),
      el("span", { class: "muted", text: chapterText(e.current_chapter, e.total_chapters) }),
      chapter,
      el("button", { text: "+1", title: "Read the next chapter", onclick: () => save({ current_chapter: e.current_chapter + 1 }) }),
      rating);
  }

  $("#library-filter").onchange = loadLibrary;

  return loadLibrary;
}
