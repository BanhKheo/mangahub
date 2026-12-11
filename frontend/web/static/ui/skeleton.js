import { el } from "./dom.js";

// skeleton returns count placeholder blocks shaped like the content that is
// loading (C-25). They shimmer slowly (S-10) and are hidden from screen
// readers; the container they go in gets aria-busy instead (see loading).
//   card  a manga card        row   a chapter row     rec   a Recommended item
//   text  a paragraph         head  the manga page head
//   lib   a library row       page  a reader page
const SHAPES = {
  card: () => el("div", { class: "sk-card" },
    el("div", { class: "skeleton sk-cover" }),
    el("div", { class: "skeleton sk-line short" }),
    el("div", { class: "skeleton sk-line" }),
    el("div", { class: "skeleton sk-line mid" })),
  row: () => el("div", { class: "skeleton sk-row" }),
  rec: () => el("div", { class: "sk-rec" },
    el("div", { class: "skeleton sk-cover" }),
    el("div", { class: "sk-lines" }, el("div", { class: "skeleton sk-line" }), el("div", { class: "skeleton sk-line short" }))),
  text: () => el("div", { class: "sk-lines" },
    el("div", { class: "skeleton sk-line" }), el("div", { class: "skeleton sk-line" }), el("div", { class: "skeleton sk-line mid" })),
  head: () => el("div", { class: "sk-head" },
    el("div", { class: "skeleton sk-cover" }),
    el("div", { class: "sk-lines" },
      el("div", { class: "skeleton sk-line short" }),
      el("div", { class: "skeleton sk-title" }),
      el("div", { class: "skeleton sk-line mid" }),
      el("div", { class: "skeleton sk-pill" }))),
  lib: () => el("div", { class: "skeleton sk-lib" }),
  page: () => el("div", { class: "skeleton sk-page" }),
};

export function skeleton(kind, count = 1) {
  return Array.from({ length: count }, () => {
    const node = SHAPES[kind]();
    node.setAttribute("aria-hidden", "true");
    return node;
  });
}

// loading fills box with skeletons and marks it busy until the next
// replaceChildren through done(box).
export function loading(box, kind, count) {
  box.setAttribute("aria-busy", "true");
  box.replaceChildren(...skeleton(kind, count));
}

export function done(box) {
  box.removeAttribute("aria-busy");
}
