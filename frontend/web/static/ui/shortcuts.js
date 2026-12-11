import { $, el } from "./dom.js";

// The keys listed in the shortcuts dialog (F-9, R-8).
const KEYS = [
  ["Anywhere", [
    [["/"], "Search"],
    [["?"], "Show this list"],
    [["Esc"], "Close a dialog, menu or suggestions"],
  ]],
  ["Reader", [
    [["←", "→"], "Previous / next page (page modes, right to left aware) or chapter (long strip)"],
    [["["], "Previous chapter"],
    [["]"], "Next chapter"],
    [["M"], "Chapter list"],
    [["S"], "Reader settings"],
    [["F"], "Full screen"],
  ]],
];

// typing reports whether a key press belongs to a text field.
export function typing(e) {
  return e.target.closest?.("input, select, textarea, [contenteditable]") != null;
}

// bindShortcuts adds the keys that work everywhere: "/" focuses the header
// search (on a phone it opens the search row first) and "?" lists the keys.
export function bindShortcuts() {
  const dialog = $("#shortcuts");
  $("#shortcuts-body").replaceChildren(...KEYS.map(([where, rows]) => el("section", {},
    el("h3", { text: where }),
    el("dl", { class: "keys" }, ...rows.flatMap(([keys, what]) => [
      el("dt", {}, ...keys.map((k) => el("kbd", { text: k }))),
      el("dd", { text: what }),
    ])))));
  dialog.addEventListener("click", (e) => { if (e.target === dialog) dialog.close(); });
  $("#shortcuts-btn").onclick = () => dialog.showModal();

  document.addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey || typing(e)) return;
    if (document.querySelector("dialog[open]") && e.key !== "?") return;
    if (e.key === "/") {
      e.preventDefault();
      const toggle = $("#search-toggle");
      if (toggle.offsetParent && !$(".topbar").classList.contains("search-open")) toggle.click();
      $("#search-q").focus();
    } else if (e.key === "?") {
      e.preventDefault();
      if (dialog.open) dialog.close();
      else if (!document.querySelector("dialog[open]")) dialog.showModal();
    }
  });
}
