import { paths } from "../routing/router.js";
import { $, el, formData, toast } from "../ui.js";
import { cover } from "./ui.js";

const PAGE_SIZE = 24;

// A manga card: cover with its status badge, then chapter count, title, author.
// It is a link, so middle-click and "open in new tab" work.
export function card(m) {
  return el("a", { class: "manga", href: "#" + paths.manga(m.id) },
    el("span", { class: "frame" }, cover(m), el("span", { class: "badge " + m.status, text: m.status })),
    el("span", { class: "meta" },
      el("span", { class: "ch mono", text: m.total_chapters ? "Ch. " + m.total_chapters : "Ch. ?" }),
      el("span", { class: "title", text: m.title }),
      el("span", { class: "sub", text: m.author })));
}

export function bindBrowse({ manga }) {
  let offset = 0;
  let rowLoaded = false;

  async function search() {
    const f = formData($("#search-form"));
    const q = $("#search-q").value.trim();
    const filters = { q, genre: f.genre, status: f.status, limit: PAGE_SIZE, offset };
    try {
      const data = await manga.search(filters);
      $("#all-title").textContent = q ? "Results for “" + q + "”" : "All manga";
      $("#result-count").textContent = data.total ? data.total + (data.total === 1 ? " title" : " titles") : "";
      if (!data.items.length) {
        $("#results").replaceChildren(el("p", { class: "empty", text: "No manga match these filters. Clear the genre or status, or search a shorter part of the title." }));
      } else {
        $("#results").replaceChildren(...data.items.map(card));
      }
      const page = Math.floor(offset / PAGE_SIZE) + 1;
      const pages = Math.max(1, Math.ceil(data.total / PAGE_SIZE));
      $("#page-info").textContent = "Page " + page + " of " + pages;
      $("#prev-page").disabled = offset === 0;
      $("#next-page").disabled = offset + PAGE_SIZE >= data.total;
    } catch (err) { toast(err.message, "error"); }
  }

  async function loadRow() {
    rowLoaded = true;
    try {
      const data = await manga.search({ status: "ongoing", limit: 18, offset: 0 });
      $("#ongoing-row").replaceChildren(...data.items.map(card));
    } catch (err) {
      rowLoaded = false;
      toast(err.message, "error");
    }
  }

  function scrollRow(dir) {
    const row = $("#ongoing-row");
    row.scrollBy({ left: dir * row.clientWidth * 0.9, behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
  }

  $("#search-form").addEventListener("submit", (e) => { e.preventDefault(); offset = 0; search(); });
  $("#search-form").onchange = (e) => { if (e.target.tagName === "SELECT") { offset = 0; search(); } };
  $("#prev-page").onclick = () => { offset = Math.max(0, offset - PAGE_SIZE); search(); $("#all-title").scrollIntoView(); };
  $("#next-page").onclick = () => { offset += PAGE_SIZE; search(); $("#all-title").scrollIntoView(); };
  $("#row-prev").onclick = () => scrollRow(-1);
  $("#row-next").onclick = () => scrollRow(1);

  return {
    load() {
      if (!rowLoaded) loadRow();
      if (!$("#results").childElementCount) search();
    },
  };
}
