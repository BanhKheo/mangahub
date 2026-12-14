// popover wires a button to a panel that drops down under it (the user
// menu, the genre menu). It follows the disclosure pattern: the button has
// aria-expanded and aria-controls; Escape, a click outside and a click on a
// link inside close it, and Escape puts focus back on the button.
export function popover(button, panel, { onOpen = null } = {}) {
  button.setAttribute("aria-expanded", "false");
  button.setAttribute("aria-controls", panel.id);
  panel.hidden = true;

  function open() {
    panel.hidden = false;
    button.setAttribute("aria-expanded", "true");
    onOpen?.();
    document.addEventListener("pointerdown", outside, true);
    document.addEventListener("keydown", escape, true);
  }
  function close({ focus = false } = {}) {
    if (panel.hidden) return;
    panel.hidden = true;
    button.setAttribute("aria-expanded", "false");
    document.removeEventListener("pointerdown", outside, true);
    document.removeEventListener("keydown", escape, true);
    if (focus) button.focus();
  }
  function outside(e) {
    if (!panel.contains(e.target) && !button.contains(e.target)) close();
  }
  function escape(e) {
    if (e.key === "Escape") { e.stopPropagation(); close({ focus: true }); }
  }

  button.addEventListener("click", () => (panel.hidden ? open() : close()));
  panel.addEventListener("click", (e) => { if (e.target.closest("a, [data-close]")) close(); });
  // Leaving the panel with Tab closes it.
  panel.addEventListener("focusout", (e) => {
    if (e.relatedTarget && !panel.contains(e.relatedTarget) && e.relatedTarget !== button) close();
  });
  return { open, close };
}
