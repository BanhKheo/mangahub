import { icon } from "../icons/icons.js";
import { GENRES } from "../manga/genres.js";
import { paths } from "../routing/router.js";
import { $, el } from "../ui/dom.js";
import { popover } from "../ui/popover.js";

// The header's menus: Genres (C-2), the notification bell (F-5), the
// account menu (C-1) and, on phones, the search toggle and the drawer that
// holds the tabs (C-4).
export function bindHeader({ session, login, logout, bell }) {
  const genreLinks = () => GENRES.map((g) => el("a", { class: "genre-link", href: "#" + paths.browse({ genre: g }), text: g }));

  // ---------- genres (C-2) ----------
  $("#genres-panel").append(
    el("p", { class: "menu-title", text: "Genres" }),
    el("div", { class: "genre-grid" }, ...genreLinks()),
    el("a", { class: "menu-foot", href: "#/browse", text: "All manga →" }));
  const genres = popover($("#genres-btn"), $("#genres-panel"), {
    onOpen: () => $("#genres-panel a")?.focus(),
  });

  // ---------- phone search (C-4) ----------
  const topbar = $(".topbar");
  const searchToggle = $("#search-toggle");
  searchToggle.onclick = () => {
    const open = !topbar.classList.contains("search-open");
    topbar.classList.toggle("search-open", open);
    searchToggle.setAttribute("aria-expanded", String(open));
    if (open) $("#search-q").focus();
  };

  // ---------- drawer (C-4) ----------
  const drawer = $("#drawer");
  $("#menu-toggle").onclick = () => { renderDrawer(); drawer.showModal(); };
  drawer.addEventListener("click", (e) => {
    if (e.target === drawer || e.target.closest("a")) drawer.close();
  });

  function renderDrawer() {
    const tabs = [["#/", "Home"], ["#/browse", "Browse"], ["#/library", "My library"], ["#/chat", "Chat"], ["#/settings", "Settings"]];
    const current = location.hash || "#/";
    drawer.replaceChildren(
      el("div", { class: "drawer-head" },
        el("p", { class: "menu-title", text: session.user ? session.user.username : "Menu" }),
        el("button", { class: "icon-btn", type: "button", "aria-label": "Close menu", onclick: () => drawer.close() }, icon("x"))),
      el("nav", { class: "drawer-nav", "aria-label": "Sections" },
        ...tabs.map(([href, text]) => el("a", { href, text, ...(current === href ? { "aria-current": "page" } : {}) }))),
      el("p", { class: "menu-title", text: "Genres" }),
      el("div", { class: "genre-grid" }, ...genreLinks()),
      el("div", { class: "drawer-account" }, ...(session.token
        ? [el("button", { class: "pill-btn", type: "button", text: "Log out", onclick: () => { drawer.close(); logout(); } })]
        : [
          el("button", { class: "pill-btn", type: "button", text: "Create account", onclick: () => { drawer.close(); login.open({ register: true }); } }),
          el("button", { class: "pill-btn primary", type: "button", text: "Sign in", onclick: () => { drawer.close(); login.open(); } }),
        ])));
  }

  // ---------- account (C-1) ----------
  let account = null;
  function render() {
    const who = $("#who");
    account?.close();
    account = null;
    if (!session.token) {
      who.replaceChildren(
        el("button", { class: "pill-btn ghost", type: "button", text: "Create account", onclick: () => login.open({ register: true }) }),
        el("button", { class: "primary pill-btn", type: "button", text: "Sign in", onclick: () => login.open() }));
      return;
    }
    const { username, role } = session.user;
    const button = el("button", { class: "avatar", type: "button", id: "user-btn", "aria-label": "Account menu for " + username, text: username.slice(0, 1).toUpperCase() });
    const panel = el("div", { class: "menu-panel user-panel", id: "user-panel" },
      el("div", { class: "user-head" },
        el("span", { class: "avatar small", "aria-hidden": "true", text: username.slice(0, 1).toUpperCase() }),
        el("span", { class: "user-name", text: username }),
        role === "admin" ? el("span", { class: "pill", text: "admin" }) : null),
      el("a", { class: "menu-item", href: "#/library", text: "My library" }),
      el("a", { class: "menu-item", href: "#/chat", text: "Chat" }),
      el("a", { class: "menu-item", href: "#/settings", text: "Settings" }),
      el("hr"),
      el("button", { class: "menu-item danger-text", type: "button", "data-close": "", text: "Log out", onclick: logout }));
    who.replaceChildren(bell.node(), el("div", { class: "menu-wrap" }, button, panel));
    account = popover(button, panel, { onOpen: () => panel.querySelector(".menu-item")?.focus() });
  }

  // close shuts every header menu; it runs on each route change.
  function close() {
    genres.close();
    account?.close();
    bell.close();
    if (drawer.open) drawer.close();
    topbar.classList.remove("search-open");
    searchToggle.setAttribute("aria-expanded", "false");
  }

  return { render, close };
}
