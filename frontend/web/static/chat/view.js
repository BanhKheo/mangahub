import { chatConnection } from "./socket.js";
import { cover } from "../manga/ui.js";
import { paths } from "../routing/router.js";
import { libraryStore } from "../store/library.js";
import { $, el } from "../ui/dom.js";
import { emptyState } from "../ui/empty.js";
import { toast } from "../ui/toast.js";

const GROUP_GAP = 5 * 60;  // s: one sender's messages closer than this share a name (C-41)
const NEAR_BOTTOM = 48;    // px: a log scrolled less than this from the end follows new lines

// The chat page (P-7). Rooms on the left: #general and one room per title in
// the member's library (the room name is the manga id). A manga room shows
// that title in its header, linking back to its page (C-40).
export function bindChat({ session, currentPage, manga }) {
  let selectedRoom = "general";
  let last = null;     // the previous line, for grouping (C-41)
  let unseen = 0;      // lines that arrived while the log was scrolled up (C-42)
  const titles = new Map(); // room → manga title, for rooms outside the library
  const log = $("#chat-log");
  const pill = $("#chat-new");

  const connection = chatConnection({
    session,
    shouldReconnect: () => currentPage() === "chat",
    onState: setChatState,
    onMessage: handleChat,
  });

  function open(room) {
    if (room) selectedRoom = room;
    renderRooms();
    renderTitle();
    connection.open(room);
  }

  function setChatState(s) {
    const state = $("#chat-state");
    state.textContent = s;
    state.className = "pill " + s;
  }

  // ---------- rooms (P-7a) ----------
  const titleOf = (room) => libraryStore.get(room)?.manga_title || titles.get(room) || null;

  function renderRooms() {
    const mine = libraryStore.all()
      .filter((e) => e.manga_title)
      .sort((a, b) => a.manga_title.localeCompare(b.manga_title))
      .map((e) => [e.manga_id, e.manga_title]);
    const rooms = [["general", "general"], ...mine];
    // A room opened from a manga page outside the library is listed too.
    if (!rooms.some(([id]) => id === selectedRoom)) rooms.splice(1, 0, [selectedRoom, titleOf(selectedRoom) || selectedRoom]);
    $("#chat-rooms").replaceChildren(...rooms.map(([id, name]) => el("a", {
      class: "room", href: "#" + paths.chat(id), title: name,
      ...(id === selectedRoom ? { "aria-current": "page" } : {}),
    }, el("span", { class: "hash", text: "#" }), el("span", { class: "room-name", text: name }))));
  }

  // ---------- room header (C-40) ----------
  async function renderTitle() {
    const room = selectedRoom;
    const box = $("#chat-title");
    if (room === "general") {
      box.replaceChildren(el("h2", { id: "chat-room", text: "#general" }));
      return;
    }
    const show = (title) => box.replaceChildren(el("a", { class: "room-manga", href: "#" + paths.manga(room) },
      el("span", { class: "room-cover" }, cover({ id: room, title })),
      el("span", { class: "room-text" },
        el("span", { class: "room-kicker", text: "Talking about" }),
        el("h2", { id: "chat-room", text: title }))));
    const known = titleOf(room);
    if (known) return show(known);
    box.replaceChildren(el("h2", { id: "chat-room", text: "#" + room }));
    try {
      const m = await manga.get(room);
      titles.set(room, m.title);
      if (selectedRoom === room) { show(m.title); renderRooms(); }
    } catch { /* not a manga id: keep the plain room name */ }
  }

  // ---------- messages ----------
  function handleChat(msg) {
    switch (msg.type) {
      case "joined":
        selectedRoom = msg.room;
        setChatState("online");
        renderRooms();
        renderTitle();
        last = null;
        unseen = 0;
        pill.hidden = true;
        log.replaceChildren(...(msg.history?.length
          ? msg.history.map(chatLine)
          : [emptyState({ title: "No messages yet", text: "Say hello to " + (titleOf(msg.room) || "#" + msg.room) + "." })]));
        toBottom();
        connection.users();
        break;
      case "users":
        $("#chat-users").replaceChildren(...msg.users.map((u) => el("li", {}, el("span", { text: u.username }),
          u.room !== selectedRoom ? el("span", { class: "muted", text: "#" + (titleOf(u.room) || u.room) }) : null)));
        break;
      case "error":
        toast(msg.message, "error");
        break;
      default: {
        const follow = nearBottom() || msg.username === session.user?.username;
        $("#chat-log .empty-state")?.remove();
        log.append(chatLine(msg));
        if (follow) toBottom();
        else { unseen++; showPill(); }
        if (msg.type === "system") connection.users();
      }
    }
  }

  // chatLine draws one message. A message from the same sender as the line
  // before, within 5 minutes, drops the name row (C-41).
  function chatLine(m) {
    const time = el("span", { class: "time", text: new Date(m.timestamp * 1000).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }) });
    if (m.type === "system") {
      last = null;
      return el("div", { class: "system" }, time, el("span", { text: m.message }));
    }
    const mine = m.username === session.user?.username;
    const grouped = last && last.username === m.username && last.type === m.type && last.to === m.to && m.timestamp - last.timestamp < GROUP_GAP;
    last = m;
    let name = mine ? "You" : m.username;
    if (m.type === "pm") name = mine ? "Whisper to " + m.to : "Whisper from " + m.username;
    return el("div", { class: "line" + (mine ? " mine" : "") + (m.type === "pm" ? " pm" : "") + (grouped ? " cont" : ""), title: grouped ? time.textContent : "" },
      grouped ? null : el("div", { class: "who" }, el("span", { class: "user", text: name }), time),
      el("p", { class: "bubble", text: m.message }));
  }

  // ---------- new messages pill (C-42) ----------
  function nearBottom() {
    return log.scrollHeight - log.scrollTop - log.clientHeight < NEAR_BOTTOM;
  }
  function toBottom() {
    log.scrollTop = log.scrollHeight;
    unseen = 0;
    pill.hidden = true;
  }
  function showPill() {
    pill.querySelector("span").textContent = unseen === 1 ? "1 new message" : unseen + " new messages";
    pill.hidden = false;
  }
  pill.onclick = toBottom;
  log.addEventListener("scroll", () => { if (!pill.hidden && nearBottom()) toBottom(); }, { passive: true });

  $("#chat-form").onsubmit = (e) => {
    e.preventDefault();
    const input = e.target.message;
    const text = input.value.trim();
    if (!text || !connection.isOpen()) return;
    const pm = text.match(/^\/pm\s+(\S+)\s+(.+)$/);
    if (pm) connection.privateMessage(pm[1], pm[2]);
    else connection.message(text);
    input.value = "";
  };

  // The room list follows the library (a title added or removed elsewhere).
  libraryStore.subscribe(() => { if (currentPage() === "chat") renderRooms(); });

  return { open, close: connection.close };
}
