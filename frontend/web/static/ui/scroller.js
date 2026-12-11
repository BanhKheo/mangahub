// scroller makes a horizontal row of cards easy to move along, for every
// kind of pointer:
//   - the ‹ › buttons scroll by about one screen of cards, and are disabled
//     at either end;
//   - a mouse can drag the row (touch and trackpads scroll it natively);
//     a drag does not open the card it started on;
//   - the row is a focusable region, so ← → scroll it from the keyboard.
// It returns refresh(), to call after the row's cards change.
export function scroller(row, { prev = null, next = null, label = "" } = {}) {
  const reduce = () => matchMedia("(prefers-reduced-motion: reduce)").matches;
  const by = (dir) => row.scrollBy({ left: dir * row.clientWidth * 0.9, behavior: reduce() ? "auto" : "smooth" });
  if (prev) prev.onclick = () => by(-1);
  if (next) next.onclick = () => by(1);

  if (label) {
    row.setAttribute("role", "region");
    row.setAttribute("aria-label", label);
    row.tabIndex = 0;
    row.addEventListener("keydown", (e) => {
      if (e.target !== row) return; // the cards' own keys win
      if (e.key === "ArrowRight") { e.preventDefault(); by(1); }
      else if (e.key === "ArrowLeft") { e.preventDefault(); by(-1); }
    });
  }

  function refresh() {
    const max = row.scrollWidth - row.clientWidth - 1;
    const scrollable = max > 0;
    if (prev) prev.disabled = !scrollable || row.scrollLeft <= 0;
    if (next) next.disabled = !scrollable || row.scrollLeft >= max;
    row.classList.toggle("at-start", row.scrollLeft <= 0);
    row.classList.toggle("at-end", !scrollable || row.scrollLeft >= max);
  }
  row.addEventListener("scroll", refresh, { passive: true });
  new ResizeObserver(refresh).observe(row);

  // ---------- mouse drag ----------
  let drag = null;
  let dragged = false;
  row.addEventListener("pointerdown", (e) => {
    if (e.pointerType !== "mouse" || e.button !== 0) return;
    drag = { x: e.clientX, left: row.scrollLeft, id: e.pointerId };
    dragged = false;
  });
  row.addEventListener("pointermove", (e) => {
    if (!drag || e.pointerId !== drag.id) return;
    const dx = e.clientX - drag.x;
    if (!dragged && Math.abs(dx) < 6) return; // a click, not a drag
    if (!dragged) {
      dragged = true;
      row.setPointerCapture(e.pointerId);
      row.classList.add("dragging");
    }
    row.scrollLeft = drag.left - dx;
  });
  const end = () => {
    if (!drag) return;
    drag = null;
    row.classList.remove("dragging");
  };
  row.addEventListener("pointerup", end);
  row.addEventListener("pointercancel", end);
  // The click that ends a drag must not open the card under the pointer.
  row.addEventListener("click", (e) => {
    if (dragged) { e.preventDefault(); e.stopPropagation(); dragged = false; }
  }, true);
  // Links and images would start the browser's own drag instead.
  row.addEventListener("dragstart", (e) => e.preventDefault());

  refresh();
  return { refresh };
}
