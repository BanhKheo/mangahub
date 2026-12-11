import { icon } from "../icons/icons.js";

const SCROLL_SLACK = 8;  // px of scroll ignored, so a shaky wheel does not flicker the bar
const TOP_ZONE = 64;     // px: the mouse this near the top brings the bar back

// Immersive mode (R-6). The reader bar slides away on scroll down and comes
// back on scroll up, on a tap in the middle of the page (toggle()), or when
// the mouse moves to the top. With the Header setting on "always" it stays.
// The motion itself is CSS, which honours reduced motion.
export function bindImmersive({ bar, page, fullButton }) {
  let lastY = scrollY;
  let always = false;

  const active = () => !page.hidden && !always;
  function setHidden(hidden) {
    bar.classList.toggle("bar-hidden", hidden && active());
  }

  addEventListener("scroll", () => {
    if (!active()) return;
    const y = scrollY;
    if (Math.abs(y - lastY) < SCROLL_SLACK) return;
    // Hide only once the reader has scrolled past the site header. (The
    // sticky bar's own offsetTop moves with the scroll, so use the page's.)
    setHidden(y > lastY && y > page.offsetTop + bar.offsetHeight);
    lastY = y;
  }, { passive: true });

  addEventListener("mousemove", (e) => {
    if (active() && e.clientY < TOP_ZONE) setHidden(false);
  }, { passive: true });

  // Keyboard focus inside the bar always shows it.
  bar.addEventListener("focusin", () => setHidden(false));

  // ---------- full screen ----------
  const canFull = !!document.documentElement.requestFullscreen;
  fullButton.hidden = !canFull;
  function syncFull() {
    const on = !!document.fullscreenElement;
    fullButton.replaceChildren(icon(on ? "minimize" : "maximize"));
    fullButton.setAttribute("aria-label", on ? "Leave full screen (F)" : "Full screen (F)");
    fullButton.title = fullButton.getAttribute("aria-label");
  }
  function toggleFull() {
    if (!canFull) return;
    if (document.fullscreenElement) document.exitFullscreen();
    else document.documentElement.requestFullscreen().catch(() => {});
  }
  document.addEventListener("fullscreenchange", syncFull);
  fullButton.onclick = toggleFull;
  syncFull();

  return {
    toggle() { setHidden(!bar.classList.contains("bar-hidden")); },
    show() { setHidden(false); lastY = scrollY; },
    setAlways(on) { always = on; if (on) setHidden(false); },
    toggleFull,
    // leave runs when the reader closes: full screen ends with it.
    leave() {
      setHidden(false);
      if (document.fullscreenElement) document.exitFullscreen();
    },
  };
}
