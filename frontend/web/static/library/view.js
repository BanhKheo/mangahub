import { paths } from "../routing/router.js";
import { busy } from "../ui/busy.js";
import { $, el } from "../ui/dom.js";
import { emptyState, errorState } from "../ui/empty.js";
import { done, loading } from "../ui/skeleton.js";
import { toast } from "../ui/toast.js";
import { chapterText, STATUSES } from "../manga/ui.js";

export function bindLibrary({ library }) {
  let seq = 0; // only the newest load may fill the list

  // quiet reloads after a change without showing skeletons again.
  async function loadLibrary({ quiet = false } = {}) {
    const box = $("#library");
    const filter = $("#library-filter");
    const mySeq = ++seq;
    if (!quiet || !box.childElementCount) loading(box, "lib", 6);
    let data;
    try {
      data = await library.list(filter.value);
    } catch (err) {
      if (mySeq !== seq) return;
      done(box);
      box.replaceChildren(errorState("Could not load your library", err, () => loadLibrary()));
      return;
    }
    if (mySeq !== seq) return;
    done(box);
    if (!data.items.length) {
      box.replaceChildren(filter.value
        ? emptyState({ title: "Nothing on this shelf", text: "No title in your library has this status.",
            action: { label: "Show all entries", run: () => { filter.value = ""; loadLibrary(); } } })
        : emptyState({ title: "Your library is empty", text: "Open a title and choose Bookmark to keep track of it here.",
            action: { label: "Browse manga", href: "#/" } }));
      return;
    }
    const groups = STATUSES.map(([status, label]) => {
      const items = data.items.filter((e) => e.status === status);
      if (!items.length) return null;
      return el("div", { class: "lib-group" },
        el("h3", {}, label, el("span", { class: "count", text: String(items.length) })),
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
        await loadLibrary({ quiet: true });
      } catch (err) { toast(err.message, "error"); }
    };
    chapter.onchange = () => save({ current_chapter: Number(chapter.value) });
    rating.onchange = () => save({ rating: Number(rating.value) });
    const next = el("button", { type: "button", text: "+1 chapter", title: "Mark the next chapter read" });
    next.onclick = () => busy(next, () => save({ current_chapter: e.current_chapter + 1 }));
    const pct = e.total_chapters > 0 ? Math.min(100, (100 * e.current_chapter) / e.total_chapters) : 0;
    return el("div", { class: "lib-row" },
      el("div", { class: "t-cell" },
        el("a", { class: "t", href: "#" + paths.manga(e.manga_id), text: e.manga_title }),
        el("div", { class: "bar", role: "progressbar", "aria-label": e.manga_title + " progress", "aria-valuemin": 0, "aria-valuemax": 100, "aria-valuenow": Math.round(pct) },
          el("div", { style: "width:" + pct + "%" }))),
      el("span", { class: "ch", text: chapterText(e.current_chapter, e.total_chapters) }),
      chapter,
      next,
      rating);
  }

  $("#library-filter").onchange = () => loadLibrary();

  return loadLibrary;
}
