import { el } from "./dom.js";

// confirm asks a yes/no question in a modal <dialog> (C-27) and resolves to
// true when the person confirms. Focus starts on Cancel, so Enter does not
// destroy anything by accident; Escape and a backdrop click cancel.
export function confirm({ title, text = "", confirmLabel = "Confirm", cancelLabel = "Cancel", danger = false }) {
  return new Promise((resolve) => {
    const cancel = el("button", { class: "pill-btn", value: "cancel", text: cancelLabel });
    const dialog = el("dialog", { class: "confirm", "aria-labelledby": "confirm-title", "aria-describedby": "confirm-text" },
      el("form", { method: "dialog" },
        el("h2", { id: "confirm-title", text: title }),
        el("p", { id: "confirm-text", class: "muted", text }),
        el("div", { class: "confirm-actions" },
          cancel,
          el("button", { class: "pill-btn primary" + (danger ? " danger" : ""), value: "ok", text: confirmLabel }))));
    dialog.addEventListener("click", (e) => { if (e.target === dialog) dialog.close("cancel"); });
    dialog.addEventListener("close", () => {
      resolve(dialog.returnValue === "ok");
      dialog.remove();
    });
    document.body.append(dialog);
    dialog.showModal();
    cancel.focus();
  });
}
