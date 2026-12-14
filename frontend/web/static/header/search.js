import { mangaRow } from "../manga/ui.js";
import { navigate, paths } from "../routing/router.js";
import { $, el } from "../ui/dom.js";

const MIN_CHARS = 2;
const DELAY = 250;   // ms after the last key press
const SHOW = 5;

// The header search (C-3, A-7). Typing 2+ characters lists up to 5 titles
// under the field, following the ARIA combobox pattern: arrow keys move
// through the list, Enter opens the highlighted title (or all results when
// none is highlighted), Escape closes the list and then clears the field.
export function bindSearch({ manga }) {
  const form = $("#header-search");
  const input = $("#search-q");
  const list = $("#search-list");
  const status = $("#search-status");
  let timer = 0;
  let seq = 0;
  let options = [];   // [{ node, run }]
  let active = -1;

  input.setAttribute("role", "combobox");
  input.setAttribute("aria-autocomplete", "list");
  input.setAttribute("aria-controls", list.id);
  input.setAttribute("aria-expanded", "false");

  input.addEventListener("input", () => {
    clearTimeout(timer);
    const q = input.value.trim();
    if (q.length < MIN_CHARS) { seq++; close(); return; }
    timer = setTimeout(() => suggest(q), DELAY);
  });

  async function suggest(q) {
    const my = ++seq;
    let data;
    try { data = await manga.search({ q, limit: SHOW, offset: 0 }); } catch { if (my === seq) close(); return; }
    if (my !== seq || input.value.trim() !== q) return;
    render(data.items, data.total, q);
  }

  function render(items, total, q) {
    options = items.map((m, i) => ({
      node: el("li", { id: "search-opt-" + i, role: "option", "aria-selected": "false" }, mangaRow(m, { tag: "span" })),
      run: () => navigate(paths.manga(m.id)),
    }));
    if (total > 0) {
      options.push({
        node: el("li", { id: "search-opt-all", role: "option", "aria-selected": "false", class: "search-all", text: "See all " + total + " results for “" + q + "”" }),
        run: () => navigate(paths.browse({ q })),
      });
    }
    list.replaceChildren(...(options.length
      ? options.map((o) => o.node)
      : [el("li", { class: "search-none", text: "No titles match “" + q + "”." })]));
    options.forEach((o, i) => { o.node.onclick = () => choose(i); });
    status.textContent = items.length ? items.length + (items.length === 1 ? " suggestion" : " suggestions") + ". Use the arrow keys to pick one." : "No titles match.";
    setActive(-1);
    list.hidden = false;
    input.setAttribute("aria-expanded", "true");
  }

  function setActive(i) {
    if (active >= 0) options[active]?.node.setAttribute("aria-selected", "false");
    active = i;
    if (i >= 0) {
      options[i].node.setAttribute("aria-selected", "true");
      input.setAttribute("aria-activedescendant", options[i].node.id);
      options[i].node.scrollIntoView({ block: "nearest" });
    } else {
      input.removeAttribute("aria-activedescendant");
    }
  }

  function choose(i) {
    const o = options[i];
    close();
    input.blur();
    o.run();
  }

  function close() {
    list.hidden = true;
    input.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
    active = -1;
  }

  input.addEventListener("keydown", (e) => {
    const open = !list.hidden && options.length;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      if (!open) return;
      e.preventDefault();
      // Moving past either end goes back to the field itself (-1), then wraps.
      let next = active + (e.key === "ArrowDown" ? 1 : -1);
      if (next >= options.length) next = -1;
      else if (next < -1) next = options.length - 1;
      setActive(next);
    } else if (e.key === "Enter" && open && active >= 0) {
      e.preventDefault();
      choose(active);
    } else if (e.key === "Escape") {
      if (!list.hidden) close();
      else input.value = "";
      e.preventDefault();
    }
  });
  // Clicks on the list must not blur the field before the click lands.
  list.addEventListener("mousedown", (e) => e.preventDefault());
  input.addEventListener("blur", close);
  input.addEventListener("focus", () => { if (input.value.trim().length >= MIN_CHARS && list.childElementCount) { list.hidden = false; input.setAttribute("aria-expanded", "true"); } });

  form.addEventListener("submit", (e) => {
    e.preventDefault();
    clearTimeout(timer);
    seq++;
    close();
    navigate(paths.browse({ q: input.value.trim() }));
  });
}
