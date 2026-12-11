import { $, el } from "./dom.js";

const MAX = 3;          // toasts on screen at once (C-24)
const DURATION = 4000;  // ms; an action toast stays longer
const ACTION_DURATION = 7000;

// toast shows a short message in the bottom right.
//   kind:   "" for information, "error" for a failure (announced as an alert, C-22)
//   action: { label, run } adds one button, such as Undo (C-23)
//   duration: ms on screen, for a toast that must stay longer (F-3)
// The timer pauses while the pointer or focus is on the toast (C-24).
export function toast(message, kind = "", { action = null, duration = 0 } = {}) {
  const box = $("#toasts");
  // The container is a polite live region; an error is an alert, so it is
  // announced at once.
  const t = el("div", kind === "error" ? { class: "toast error", role: "alert" } : { class: "toast " + kind },
    el("span", { text: message }));
  if (action) {
    t.append(el("button", { class: "link", type: "button", text: action.label, onclick: () => {
      dismiss();
      action.run();
    } }));
  }

  let left = duration || (action ? ACTION_DURATION : DURATION);
  let started = 0;
  let timer = 0;
  const run = () => { started = Date.now(); timer = setTimeout(dismiss, left); };
  const pause = () => { if (!timer) return; clearTimeout(timer); timer = 0; left -= Date.now() - started; };
  function dismiss() {
    clearTimeout(timer);
    t.remove();
  }
  t.addEventListener("mouseenter", pause);
  t.addEventListener("focusin", pause);
  t.addEventListener("mouseleave", () => { if (!t.contains(document.activeElement)) run(); });
  t.addEventListener("focusout", (e) => { if (!t.contains(e.relatedTarget) && !t.matches(":hover")) run(); });

  box.append(t);
  while (box.children.length > MAX) box.firstElementChild.remove();
  run();
  return dismiss;
}
