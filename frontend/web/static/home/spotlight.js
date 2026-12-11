import { icon } from "../icons/icons.js";
import { cover } from "../manga/ui.js";
import { coverURL } from "../reader/api.js";
import { paths } from "../routing/router.js";
import { busy } from "../ui/busy.js";
import { el } from "../ui/dom.js";
import { toast } from "../ui/toast.js";

export const INTERVAL = 7000; // ms per slide while playing
const SWIPE = 50;             // px a finger must move to change the slide

// createSpotlight runs the Home spotlight (P-1): one big title at a time.
// It moves on by itself every 7 seconds and also by the arrows, the dots,
// a swipe, or ← → while it has focus. To stay usable (WCAG 2.2.2):
//   - a Pause button stops it for good, and Play starts it again;
//   - it holds while the pointer is over it, while it has keyboard focus,
//     while it is off screen and while the tab is hidden;
//   - with reduced motion it starts paused;
//   - slides it changes by itself are not announced (aria-live off); the
//     ones a person picks are.
export function createSpotlight(root, { library, requireLogin }) {
  const reduced = matchMedia("(prefers-reduced-motion: reduce)");
  let slides = [];
  let slide = 0;
  let playing = !reduced.matches;
  let hovered = false;
  let focused = false;
  let onScreen = true;
  let timer = 0;
  let remaining = INTERVAL;
  let startedAt = 0;

  const bg = el("img", { src: "", alt: "" });
  const stage = el("div", { class: "spot-stage", "aria-live": "off" });
  const dots = el("div", { class: "spot-dots" });
  const play = el("button", { class: "round spot-play", type: "button", "data-act": "play", onclick: () => setPlaying(!playing) });
  const nav = el("div", { class: "spot-nav" },
    play,
    el("button", { class: "round", type: "button", "aria-label": "Previous title", "data-act": "prev", onclick: () => go(slide - 1) }, icon("chevron-left")),
    dots,
    el("button", { class: "round", type: "button", "aria-label": "Next title", "data-act": "next", onclick: () => go(slide + 1) }, icon("chevron-right")));

  // ---------- what holds the timer ----------
  root.addEventListener("pointerenter", (e) => { if (e.pointerType === "mouse") { hovered = true; update(); } });
  root.addEventListener("pointerleave", () => { hovered = false; update(); });
  root.addEventListener("focusin", () => { focused = true; update(); });
  root.addEventListener("focusout", (e) => { if (!root.contains(e.relatedTarget)) { focused = false; update(); } });
  document.addEventListener("visibilitychange", update);
  // Off screen covers both scrolling away and leaving Home (a hidden page).
  new IntersectionObserver(([entry]) => { onScreen = entry.isIntersecting; update(); }).observe(root);

  root.addEventListener("keydown", (e) => {
    if (e.target.closest("input, textarea") || e.altKey || e.ctrlKey || e.metaKey) return;
    if (e.key === "ArrowLeft") { e.preventDefault(); go(slide - 1); }
    else if (e.key === "ArrowRight") { e.preventDefault(); go(slide + 1); }
  });

  // A horizontal swipe on a touch screen changes the slide.
  let swipe = null;
  root.addEventListener("pointerdown", (e) => { if (e.pointerType !== "mouse") swipe = { x: e.clientX, y: e.clientY }; });
  root.addEventListener("pointerup", (e) => {
    if (!swipe) return;
    const dx = e.clientX - swipe.x, dy = e.clientY - swipe.y;
    swipe = null;
    if (Math.abs(dx) > SWIPE && Math.abs(dx) > Math.abs(dy)) go(slide + (dx < 0 ? 1 : -1));
  });
  root.addEventListener("pointercancel", () => { swipe = null; });

  function running() {
    return playing && slides.length > 1 && !hovered && !focused && onScreen && !document.hidden;
  }

  // update starts or holds the timer. Holding keeps the time left, so the
  // slide does not jump the moment the pointer leaves.
  function update() {
    if (running()) {
      if (!timer) {
        startedAt = performance.now();
        timer = setTimeout(() => { timer = 0; remaining = INTERVAL; go(slide + 1, { auto: true }); }, remaining);
      }
      root.dataset.running = "";
    } else {
      if (timer) {
        clearTimeout(timer);
        timer = 0;
        remaining = Math.max(0, remaining - (performance.now() - startedAt));
      }
      delete root.dataset.running;
    }
  }

  function setPlaying(on) {
    playing = on;
    remaining = INTERVAL;
    if (timer) { clearTimeout(timer); timer = 0; }
    paintPlay();
    renderDots(); // restarts the dot's progress bar
    update();
  }

  function paintPlay() {
    root.toggleAttribute("data-playing", playing);
    play.setAttribute("aria-label", playing ? "Pause the spotlight" : "Play the spotlight");
    play.replaceChildren(icon(playing ? "pause" : "play"));
  }

  // go shows slide i. A slide a person picked is announced; one the timer
  // picked is not. Focus stays on the control that was used.
  function go(i, { auto = false } = {}) {
    if (!slides.length) return;
    slide = (i + slides.length) % slides.length;
    if (!auto) {
      remaining = INTERVAL;
      if (timer) { clearTimeout(timer); timer = 0; }
    }
    stage.setAttribute("aria-live", auto ? "off" : "polite");
    const act = root.contains(document.activeElement) ? document.activeElement.dataset.act : null;
    render();
    if (act === "dot") dots.querySelector("[aria-current]")?.focus();
    update();
  }

  function renderDots() {
    dots.replaceChildren(...slides.map((s, i) => el("button", {
      class: "spot-dot", type: "button", "data-act": "dot", "aria-label": "Show " + s.title,
      ...(i === slide ? { "aria-current": "true" } : {}),
      onclick: () => go(i),
    })));
  }

  function render() {
    const m = slides[slide];
    bg.src = coverURL(m.id);
    const bookmark = el("button", { class: "pill-btn", type: "button" }, icon("bookmark"), el("span", { text: "Bookmark" }));
    bookmark.onclick = () => requireLogin("Sign in to add " + m.title + " to your library.", () => busy(bookmark, async () => {
      try { await library.add(m.id, "plan_to_read"); toast("Added " + m.title + " to your library"); } catch (err) { toast(err.message, "error"); }
    }));
    stage.replaceChildren(el("div", { class: "spot-slide", role: "group", "aria-roledescription": "slide", "aria-label": (slide + 1) + " of " + slides.length },
      el("a", { class: "spot-cover", href: "#" + paths.manga(m.id), tabindex: "-1", "aria-hidden": "true" }, cover(m)),
      el("div", { class: "spot-info" },
        el("div", { class: "tags" },
          el("a", { class: "chip status " + m.status, href: "#" + paths.browse({ status: m.status }), text: m.status }),
          ...m.genres.slice(0, 3).map((g) => el("a", { class: "chip", href: "#" + paths.browse({ genre: g }), text: g }))),
        el("h2", {}, el("a", { href: "#" + paths.manga(m.id), text: m.title })),
        el("p", { class: "spot-meta mono", text: m.author + " · " + m.total_chapters + " chapters" }),
        el("p", { class: "spot-desc", text: m.description }),
        el("div", { class: "spot-actions" },
          el("a", { class: "pill-btn primary btn-link", href: "#" + paths.manga(m.id, { start: true }) }, icon("book"), el("span", { text: "Start reading" })),
          bookmark))));
    renderDots();
  }

  return {
    // set shows a new list of titles from the first one.
    set(list) {
      slides = list;
      slide = 0;
      remaining = INTERVAL;
      root.hidden = !slides.length;
      if (!slides.length) return;
      root.replaceChildren(el("div", { class: "spot-bg", "aria-hidden": "true" }, bg), stage, nav);
      nav.hidden = slides.length < 2;
      paintPlay();
      render();
      update();
    },
  };
}
