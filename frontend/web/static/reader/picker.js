import { publisher } from "../manga/chapters.js";
import { $, el } from "../ui/dom.js";

// The chapter picker (R-3): a searchable list of the loaded chapters. Read
// chapters are dimmed and the open one is marked. Scrolling near the end of
// the list loads the next 100 chapters.
//
// source supplies the data:
//   chapters()        the loaded chapters, in reading order
//   current()         index of the open chapter
//   readUpTo()        last chapter number read (0 for none)
//   hasMore()         whether the server holds more chapters
//   loadMore()        loads the next page; resolves when it is in chapters()
//   label(ch)         the text for a chapter
//   pick(i)           opens chapter i
export function bindPicker(source) {
  const dialog = $("#reader-picker");
  const find = $("#picker-find");
  const list = $("#picker-list");
  const more = $("#picker-more");
  let loading = false;

  function render() {
    const q = find.value.trim().toLowerCase();
    const chapters = source.chapters();
    const current = source.current();
    const readUpTo = source.readUpTo();
    const rows = [];
    chapters.forEach((ch, i) => {
      const text = source.label(ch) + (ch.title ? ": " + ch.title : "");
      if (q && !text.toLowerCase().includes(q)) return;
      const read = Number(ch.chapter) > 0 && Number(ch.chapter) <= readUpTo;
      const props = { type: "button", class: "picker-row" + (read ? " read" : ""), onclick: () => choose(i) };
      if (i === current) props["aria-current"] = "true";
      if (ch.external_url) props.disabled = "";
      rows.push(el("li", {}, el("button", props,
        el("span", { class: "picker-name", text }),
        el("span", { class: "picker-meta", text: ch.external_url ? "On " + publisher(ch.external_url) : read ? "Read" : ch.group || "" }))));
    });
    if (!rows.length) rows.push(el("li", { class: "muted picker-empty", text: q ? "No loaded chapter matches “" + find.value.trim() + "”." : "No chapters." }));
    list.replaceChildren(...rows);
    more.hidden = !source.hasMore();
    more.textContent = loading ? "Loading chapters…" : "Load more chapters";
  }

  function choose(i) {
    dialog.close();
    source.pick(i);
  }

  async function loadMore() {
    if (loading || !source.hasMore()) return;
    loading = true;
    render();
    try { await source.loadMore(); } finally {
      loading = false;
      if (dialog.open) render();
    }
  }

  // Near the end of the list (the button scrolls into view): load more.
  const watcher = new IntersectionObserver((entries) => {
    if (entries.some((e) => e.isIntersecting) && !find.value.trim()) loadMore();
  }, { root: list.parentElement, rootMargin: "0px 0px 200px 0px" });
  watcher.observe(more);

  more.onclick = loadMore;
  find.addEventListener("input", render);
  dialog.addEventListener("click", (e) => { if (e.target === dialog) dialog.close(); });

  return {
    open() {
      if (dialog.open) return dialog.close();
      find.value = "";
      render();
      dialog.showModal();
      list.querySelector("[aria-current]")?.scrollIntoView({ block: "center" });
      find.focus();
    },
    // refresh redraws an open picker after the list grew.
    refresh() { if (dialog.open) render(); },
  };
}
