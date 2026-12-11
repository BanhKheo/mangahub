import { el } from "./dom.js";

// emptyState is the block shown when a view has nothing to show or its
// request failed (C-26): a short title, the explanation and at most one
// action. action is { label, run } for a button or { label, href } for a link.
// An error state always offers Try again (F-7): see errorState.
export function emptyState({ title, text = "", action = null, error = false }) {
  const box = el("div", error ? { class: "empty-state error", role: "alert" } : { class: "empty-state" },
    el("p", { class: "empty-title", text: title }),
    text ? el("p", { class: "empty-text", text }) : null);
  if (action?.href) box.append(el("a", { class: "pill-btn btn-link", href: action.href, text: action.label }));
  else if (action) box.append(el("button", { class: "pill-btn", type: "button", text: action.label, onclick: action.run }));
  return box;
}

// errorState explains a failed request and re-runs it with Try again.
export function errorState(title, err, retry) {
  return emptyState({ title, text: err.message, error: true, action: { label: "Try again", run: retry } });
}
