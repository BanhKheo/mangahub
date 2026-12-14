import { icon } from "../icons/icons.js";
import { navigate, paths } from "../routing/router.js";
import { el } from "../ui/dom.js";
import { popover } from "../ui/popover.js";
import { ago } from "../ui/time.js";
import { toast } from "../ui/toast.js";
import { notifyConnection } from "./socket.js";
import { addNotice, readNotices, unreadCount, writeNotices } from "./store.js";

// The notification bell (F-5): members hear about new chapters of the
// titles in their library while the site is open. The server pushes a
// "release" notice over /ws/notify; the bell counts the unread ones, and a
// toast offers to open the title. onRelease runs for every notice, so
// cached pages can be refreshed.
export function bindBell({ session, onRelease }) {
  let items = [];
  let user = null;
  let menu = null;

  const button = el("button", { class: "round bell", type: "button", id: "bell-btn" }, icon("bell"), el("span", { class: "bell-count", "aria-hidden": "true" }));
  const panel = el("div", { class: "menu-panel bell-panel", id: "bell-panel" });
  const wrap = el("div", { class: "menu-wrap" }, button, panel);
  menu = popover(button, panel, {
    onOpen: () => {
      render(true);
      // Seen once the list is open: the badge clears, the rows stay marked
      // until the next time.
      items = items.map((n) => ({ ...n, read: true }));
      save();
      paintButton();
      panel.querySelector("a, button")?.focus();
    },
  });

  const socket = notifyConnection({
    session,
    onNotice(message) {
      if (message.type !== "release") return;
      items = addNotice(items, message);
      save();
      paintButton();
      if (!panel.hidden) render(false);
      onRelease?.(message);
      toast("New chapter: " + message.manga_title + " ch. " + message.chapter, "", {
        action: { label: "Open", run: () => navigate(paths.manga(message.manga_id)) },
      });
    },
  });

  function save() {
    writeNotices(user, items);
  }

  function paintButton() {
    const n = unreadCount(items);
    button.setAttribute("aria-label", n ? "Notifications, " + n + " unread" : "Notifications");
    button.querySelector(".bell-count").textContent = n > 9 ? "9+" : n ? String(n) : "";
  }

  // render fills the panel; unreadMarks shows which notices are new.
  function render(unreadMarks) {
    panel.replaceChildren(
      el("div", { class: "bell-head" },
        el("p", { class: "menu-title", text: "Notifications" }),
        items.length ? el("button", { class: "link", type: "button", text: "Clear", onclick: () => { items = []; save(); paintButton(); render(false); button.focus(); } }) : null),
      items.length
        ? el("ul", { class: "bell-list" }, ...items.map((n) => el("li", {},
          el("a", { class: "bell-item" + (unreadMarks && !n.read ? " unread" : ""), href: "#" + paths.manga(n.mangaId) },
            el("span", { class: "bell-title", text: n.title + " · ch. " + n.chapter }),
            el("span", { class: "bell-when mono", text: "New chapter · " + ago(n.at) })))))
        : el("p", { class: "bell-empty muted", text: "New chapters of the titles in your library show up here while MangaHub is open." }));
  }

  return {
    // node is the bell for the header; it is the same element every time.
    node: () => wrap,
    // start follows the session: it connects for a member and stops for a guest.
    start() {
      const name = session.user?.username || null;
      if (!session.token) { socket.close(); menu.close(); user = null; items = []; return; }
      if (name !== user) { user = name; items = readNotices(user); }
      paintButton();
      socket.open();
    },
    close: () => menu.close(),
  };
}
