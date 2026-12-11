// The one icon set (S-12): outline icons on a 24px grid, stroke 2, drawn in
// currentColor by the svg rule in base.css. Every SVG path in the UI lives
// here; markup asks for an icon with <svg data-icon="name"></svg>.
const PATHS = {
  search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>',
  "chevron-left": '<path d="m15 18-6-6 6-6"/>',
  "chevron-right": '<path d="m9 18 6-6-6-6"/>',
  book: '<path d="M4 5a2 2 0 0 1 2-2h5v17H6a2 2 0 0 0-2 2z"/><path d="M20 5a2 2 0 0 0-2-2h-5v17h5a2 2 0 0 1 2 2z"/>',
  bookmark: '<path d="M6 3h12v18l-6-4-6 4z"/>',
  chat: '<path d="M21 12a8 8 0 0 1-11.6 7.1L4 20l1-4.6A8 8 0 1 1 21 12z"/>',
  bolt: '<path d="M13 2 4 14h7l-1 8 9-12h-7z"/>',
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>',
  sort: '<path d="M12 5v14M6 13l6 6 6-6"/>',
  x: '<path d="M18 6 6 18M6 6l12 12"/>',
};

// The brand mark is drawn on a 32px grid.
const BRAND = '<rect x="2" y="2" width="28" height="28" rx="6"/><path d="M2 14h17M19 2v28"/><rect class="fill" x="22" y="17" width="5" height="10"/>';

function draw(svg, name) {
  const brand = name === "brand";
  const paths = brand ? BRAND : PATHS[name];
  if (!paths) throw new Error("unknown icon: " + name);
  svg.setAttribute("viewBox", brand ? "0 0 32 32" : "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.innerHTML = paths; // fixed path data from this file, never user text
  return svg;
}

// icon builds a new <svg> for name.
export function icon(name, className = "") {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  if (className) svg.setAttribute("class", className);
  return draw(svg, name);
}

// fillIcons draws every <svg data-icon="name"> placeholder under root.
export function fillIcons(root = document) {
  for (const svg of root.querySelectorAll("svg[data-icon]")) draw(svg, svg.dataset.icon);
}
