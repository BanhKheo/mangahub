import { $, el, formData, toast } from "../ui.js";
import { cover } from "./ui.js";

const PAGE_SIZE = 24;

export function bindBrowse({ manga, openManga }) {
  let offset = 0;

  async function search() {
    const f = formData($("#search-form"));
    const filters = { q: f.q, genre: f.genre, status: f.status, limit: PAGE_SIZE, offset };
    try {
      const data = await manga.search(filters);
      $("#result-count").textContent = data.total ? data.total + " manga found" : "No manga found. Try broader search terms.";
      $("#results").replaceChildren(...data.items.map((m) =>
        el("button", { class: "manga card", onclick: () => openManga(m.id) },
          cover(m),
          el("div", { class: "meta" },
            el("span", { class: "title", text: m.title }),
            el("span", { class: "sub", text: m.author }),
            el("span", {}, el("span", { class: "pill " + m.status, text: m.status }), " ",
              el("span", { class: "sub", text: (m.total_chapters || "?") + " ch." })),
          ))));
      const page = Math.floor(offset / PAGE_SIZE) + 1;
      const pages = Math.max(1, Math.ceil(data.total / PAGE_SIZE));
      $("#page-info").textContent = "Page " + page + " of " + pages;
      $("#prev-page").disabled = offset === 0;
      $("#next-page").disabled = offset + PAGE_SIZE >= data.total;
    } catch (err) { toast(err.message, "error"); }
  }

  $("#search-form").onsubmit = (e) => { e.preventDefault(); offset = 0; search(); };
  $("#search-form").onchange = (e) => { if (e.target.tagName === "SELECT") { offset = 0; search(); } };
  $("#prev-page").onclick = () => { offset = Math.max(0, offset - PAGE_SIZE); search(); };
  $("#next-page").onclick = () => { offset += PAGE_SIZE; search(); };

  return search;
}
