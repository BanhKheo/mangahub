import { el } from "../ui/dom.js";

const RETRY_AFTER = 2000; // ms before a failed page tries once more by itself (R-9)
const PRELOAD = 3;        // pages loaded ahead in the page modes (R-2)
const DOUBLE_MIN = 1000;  // px: narrower screens show one page in double mode

// createPages draws one chapter's pages in the chosen mode (R-2):
//   strip   every page in a vertical strip; the page crossing the middle of
//           the screen is the current one (R-4)
//   single  one page fitted to the screen; click a side or swipe to turn
//   double  two pages side by side (the first page alone, it is the cover)
// Callbacks: onPage(index, total) when the current page changes, onEnd(true)
// when the reader moves past the last page and onEnd(false) when it comes
// back, onToggleBars() for a click in the middle of the page.
export function createPages(box, { onPage, onEnd, onToggleBars }) {
  let urls = [];
  let settings = null;
  let index = 0;          // current page (strip) or first page of the spread
  let atEnd = false;
  let observer = null;
  let preloaded = new Map();

  // ---------- one page image, with one automatic retry (R-9) ----------
  function pageImage(n, { eager = false } = {}) {
    const img = el("img", { src: urls[n], alt: "Page " + (n + 1) + " of " + urls.length, decoding: "async", loading: eager ? "eager" : "lazy", "data-page": String(n) });
    let retried = false;
    img.addEventListener("error", function failed() {
      if (!retried) {
        retried = true;
        setTimeout(() => { img.src = urls[n] + (urls[n].includes("?") ? "&" : "?") + "retry=1"; }, RETRY_AFTER);
        return;
      }
      img.removeEventListener("error", failed);
      const box = el("div", { class: "page-failed", "data-page": String(n) },
        el("span", { text: "Page " + (n + 1) + " did not load." }),
        el("button", { type: "button", class: "pill-btn", text: "Load page " + (n + 1) + " again", onclick: () => {
          const again = pageImage(n, { eager: true });
          box.replaceWith(again);
          observer?.observe(again);
        } }));
      img.replaceWith(box);
      observer?.unobserve(img);
      observer?.observe(box);
    });
    return img;
  }

  // ---------- long strip ----------
  function renderStrip(startAt) {
    const strip = el("div", { class: "strip" }, ...urls.map((_, n) => pageImage(n, { eager: n <= startAt + 2 })));
    box.replaceChildren(strip);
    observer = new IntersectionObserver((entries) => {
      for (const e of entries) {
        if (!e.isIntersecting) continue;
        index = Number(e.target.dataset.page);
        onPage(index, urls.length);
      }
    }, { rootMargin: "-50% 0px -50% 0px" });
    for (const node of strip.children) observer.observe(node);
    // A tap in the middle third shows or hides the bars (R-6).
    strip.addEventListener("click", (e) => {
      if (e.target.closest("button")) return;
      const r = strip.getBoundingClientRect();
      const x = (e.clientX - r.left) / r.width;
      if (x > 1 / 3 && x < 2 / 3) onToggleBars();
    });
    if (startAt > 0) scrollToPage(strip, startAt);
    else onPage(0, urls.length);
  }

  // Pages above the one to resume have no height until they load, so wait
  // for them (at most 3 seconds) before scrolling.
  function scrollToPage(strip, n) {
    const above = [...strip.children].slice(0, n + 1);
    const ready = above.map((img) => (img.complete ? null : new Promise((r) => {
      img.addEventListener("load", r, { once: true });
      img.addEventListener("error", r, { once: true });
    }))).filter(Boolean);
    Promise.race([Promise.all(ready), new Promise((r) => setTimeout(r, 3000))]).then(() => {
      if (strip.isConnected) strip.children[n]?.scrollIntoView({ block: "start" });
    });
  }

  // ---------- single and double page ----------
  const isDouble = () => settings.mode === "double" && innerWidth >= DOUBLE_MIN;

  // spreadStart is the first page of the spread holding page n.
  function spreadStart(n) {
    if (!isDouble() || n === 0) return n;
    return n % 2 === 1 ? n : n - 1;
  }
  function spreadPages(start) {
    if (!isDouble() || start === 0) return [start];
    return start + 1 < urls.length ? [start, start + 1] : [start];
  }

  function renderPaged() {
    const view = el("div", { class: "paged" + (isDouble() ? " double" : "") });
    box.replaceChildren(view);
    showSpread(spreadStart(index));

    // Thirds: the outer ones turn the page (swapped for right to left), the
    // middle one shows or hides the bars.
    view.addEventListener("click", (e) => {
      if (e.target.closest("button")) return;
      const r = view.getBoundingClientRect();
      const x = (e.clientX - r.left) / r.width;
      if (x > 1 / 3 && x < 2 / 3) return onToggleBars();
      const forward = (x >= 2 / 3) !== (settings.direction === "rtl");
      forward ? next() : prev();
    });
    let startX = null;
    view.addEventListener("pointerdown", (e) => { if (e.pointerType !== "mouse") startX = e.clientX; });
    view.addEventListener("pointerup", (e) => {
      if (startX == null) return;
      const dx = e.clientX - startX;
      startX = null;
      if (Math.abs(dx) < 50) return;
      // A swipe to the left shows the page on the right: next in LTR.
      const forward = (dx < 0) !== (settings.direction === "rtl");
      forward ? next() : prev();
    });
  }

  function showSpread(start) {
    index = start;
    const view = box.querySelector(".paged");
    let pages = spreadPages(start);
    if (settings.direction === "rtl") pages = [...pages].reverse();
    view.replaceChildren(...pages.map((n) => preloaded.get(n) || pageImage(n, { eager: true })));
    const last = Math.max(...spreadPages(start));
    onPage(last, urls.length);
    for (let n = last + 1; n <= last + PRELOAD && n < urls.length; n++) {
      if (!preloaded.has(n)) preloaded.set(n, pageImage(n, { eager: true }));
    }
  }

  function next() {
    if (settings.mode === "strip" || atEnd) return false;
    const after = Math.max(...spreadPages(index)) + 1;
    if (after >= urls.length) {
      atEnd = true;
      box.hidden = true;
      onEnd(true);
      return true;
    }
    showSpread(after);
    return true;
  }

  function prev() {
    if (settings.mode === "strip") return false;
    if (atEnd) {
      atEnd = false;
      box.hidden = false;
      onEnd(false);
      return true;
    }
    if (index === 0) return false;
    showSpread(spreadStart(index - 1));
    return true;
  }

  function render(startAt) {
    observer?.disconnect();
    observer = null;
    atEnd = false;
    box.hidden = false;
    box.dataset.mode = settings.mode;
    box.dataset.fit = settings.fit;
    box.style.setProperty("--reader-w", settings.width === "full" ? "100%" : settings.width + "px");
    box.style.setProperty("--reader-gap", settings.gap + "px");
    if (settings.mode === "strip") {
      renderStrip(startAt);
    } else {
      index = Math.min(startAt, urls.length - 1);
      renderPaged();
    }
  }

  return {
    load(pageUrls, s, { startAt = 0 } = {}) {
      urls = pageUrls;
      settings = s;
      preloaded = new Map();
      render(Math.min(Math.max(0, startAt), urls.length - 1));
    },
    // A settings change redraws at the same page.
    update(s) {
      const modeChanged = !settings || s.mode !== settings.mode;
      settings = s;
      if (!urls.length) return;
      if (modeChanged || s.mode !== "strip") render(index);
      else {
        box.dataset.fit = s.fit;
        box.style.setProperty("--reader-w", s.width === "full" ? "100%" : s.width + "px");
        box.style.setProperty("--reader-gap", s.gap + "px");
      }
    },
    next,
    prev,
    clear() {
      observer?.disconnect();
      observer = null;
      urls = [];
      box.hidden = false;
    },
    isPaged: () => settings?.mode !== "strip",
  };
}
