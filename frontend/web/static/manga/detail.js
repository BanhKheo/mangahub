import { $, el, toast } from "../ui.js";
import { chapterText, cover, STATUSES } from "./ui.js";

export function bindMangaDetail({ manga, library, session, discuss }) {
  async function openManga(id) {
    let m;
    try { m = await manga.get(id); } catch (err) { return toast(err.message, "error"); }
    const body = $("#detail-body");
    const mine = m.my_entry;
    const chapterInput = el("input", { type: "number", min: 0, value: mine ? mine.current_chapter : 0, "aria-label": "Chapter" });
    const statusSelect = el("select", { "aria-label": "Status" },
      ...STATUSES.map(([v, label]) => el("option", { value: v, text: label })));
    statusSelect.value = mine ? mine.status : "reading";

    const actions = el("div", { class: "actions" });
    if (mine) {
      actions.append(
        el("label", { text: "Chapter " }, chapterInput),
        statusSelect,
        el("button", { class: "primary", text: "Save progress", onclick: async () => {
          try {
            await library.update(m.id, { current_chapter: Number(chapterInput.value), status: statusSelect.value });
            toast("Progress saved and synced");
            openManga(m.id);
          } catch (err) { toast(err.message, "error"); }
        } }),
        el("button", { text: "Remove", onclick: async () => {
          try { await library.remove(m.id); toast("Removed from library"); openManga(m.id); } catch (err) { toast(err.message, "error"); }
        } }),
      );
    } else {
      actions.append(statusSelect, el("button", { class: "primary", text: "Add to library", onclick: async () => {
        try { await library.add(m.id, statusSelect.value); toast("Added to your library"); openManga(m.id); } catch (err) { toast(err.message, "error"); }
      } }));
    }
    actions.append(el("button", { text: "Discuss in chat", onclick: () => {
      $("#detail").close();
      discuss(m.id);
    } }));
    if (session.user && session.user.role === "admin" && m.status !== "completed") {
      actions.append(el("button", { text: "Release next chapter", onclick: async () => {
        try {
          const r = await manga.release(m.id);
          toast(r.title + " chapter " + r.total_chapters + " released; followers notified over UDP");
          openManga(m.id);
        } catch (err) { toast(err.message, "error"); }
      } }));
    }

    body.replaceChildren(
      el("div", { class: "detail-head" }, cover(m),
        el("div", {},
          el("h2", { text: m.title }),
          el("div", { class: "muted", text: m.author }),
          el("div", { class: "tags" }, ...m.genres.map((g) => el("span", { class: "pill", text: g }))),
          el("div", {}, el("span", { class: "pill " + m.status, text: m.status }), " ",
            el("span", { class: "muted", text: (m.total_chapters || "unknown") + " chapters" })))),
      el("p", { text: m.description }),
      mine ? el("div", { class: "mine" },
        el("strong", { text: "Your progress: " }),
        el("span", { text: "chapter " + chapterText(mine.current_chapter, mine.total_chapters) + ", " + mine.status.replaceAll("_", " ") +
          (mine.rating ? ", rated " + mine.rating + "/10" : "") })) : null,
      actions,
    );
    if (!$("#detail").open) $("#detail").showModal();
  }

  return openManga;
}
