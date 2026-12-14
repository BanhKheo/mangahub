import { icon } from "../icons/icons.js";
import { el } from "./dom.js";

// pager is the numbered page list (C-21): ‹ 1 2 3 … 8 › plus "Go to page".
// Every page is a link built by href(n), so the page lives in the URL.
// go(n) is called by "Go to page".
export function pager({ page, pages, href, go }) {
  const nav = el("nav", { class: "pager", "aria-label": "Pages" });
  if (pages <= 1) return nav;

  const link = (n, content, label) => {
    if (n < 1 || n > pages) return el("span", { class: "page-link disabled", "aria-hidden": "true" }, content);
    const a = el("a", { class: "page-link", href: href(n), "aria-label": label || "Page " + n }, content);
    if (n === page && !label) a.setAttribute("aria-current", "page");
    return a;
  };

  nav.append(link(page - 1, icon("chevron-left"), "Previous page"));
  for (const n of numbers(page, pages)) {
    nav.append(n === "…" ? el("span", { class: "page-gap", "aria-hidden": "true", text: "…" }) : link(n, String(n)));
  }
  nav.append(link(page + 1, icon("chevron-right"), "Next page"));

  const input = el("input", { type: "number", min: 1, max: pages, inputmode: "numeric", "aria-label": "Page number", placeholder: String(page) });
  nav.append(el("form", { class: "page-go", onsubmit: (e) => {
    e.preventDefault();
    const n = Math.min(pages, Math.max(1, Math.round(Number(input.value))));
    if (n) go(n);
  } }, el("label", { class: "sr-only", text: "Go to page" }), input, el("button", { class: "pill-btn", type: "submit", text: "Go" })));
  return nav;
}

// numbers lists the first and last page, the current one and its
// neighbours, with "…" for the gaps: 1 … 4 5 6 … 20.
function numbers(page, pages) {
  const keep = new Set([1, pages, page - 1, page, page + 1]);
  if (page <= 3) [2, 3, 4].forEach((n) => keep.add(n));
  if (page >= pages - 2) [pages - 1, pages - 2, pages - 3].forEach((n) => keep.add(n));
  const list = [...keep].filter((n) => n >= 1 && n <= pages).sort((a, b) => a - b);
  const out = [];
  list.forEach((n, i) => {
    if (i && n - list[i - 1] > 1) out.push(n - list[i - 1] === 2 ? n - 1 : "…");
    out.push(n);
  });
  return out;
}
