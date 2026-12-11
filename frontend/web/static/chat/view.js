import { chatConnection } from "./socket.js";
import { navigate, paths } from "../routing/router.js";
import { $, el } from "../ui/dom.js";
import { emptyState } from "../ui/empty.js";
import { toast } from "../ui/toast.js";

export function bindChat({ session, currentPage }) {
  let selectedRoom = "general";
  const connection = chatConnection({
    session,
    shouldReconnect: () => currentPage() === "chat",
    onState: setChatState,
    onMessage: handleChat,
  });

  function open(room) {
    if (room) selectedRoom = room;
    connection.open(room);
  }

  function setChatState(s) {
    const pill = $("#chat-state");
    pill.textContent = s;
    pill.className = "pill " + s;
  }

  function handleChat(msg) {
    switch (msg.type) {
      case "joined":
        selectedRoom = msg.room;
        setChatState("online");
        $("#chat-room").textContent = "#" + msg.room;
        $("#chat-log").replaceChildren(...(msg.history?.length
          ? msg.history.map(chatLine)
          : [emptyState({ title: "No messages yet", text: "Say hello to #" + msg.room + "." })]));
        scrollChat();
        connection.users();
        break;
      case "users":
        $("#chat-users").replaceChildren(...msg.users.map((u) => el("li", {}, el("span", { text: u.username }),
          u.room !== selectedRoom ? el("span", { class: "muted", text: "#" + u.room }) : null)));
        break;
      case "error":
        toast(msg.message, "error");
        break;
      default:
        $("#chat-log .empty-state")?.remove();
        $("#chat-log").append(chatLine(msg));
        scrollChat();
        if (msg.type === "system") connection.users();
    }
  }

  function chatLine(m) {
    const time = el("span", { class: "time", text: new Date(m.timestamp * 1000).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }) });
    if (m.type === "system") return el("div", { class: "system" }, time, el("span", { text: m.message }));
    const mine = m.username === session.user.username;
    let name = mine ? "You" : m.username;
    if (m.type === "pm") name = mine ? "Whisper to " + m.to : "Whisper from " + m.username;
    return el("div", { class: "line" + (mine ? " mine" : "") + (m.type === "pm" ? " pm" : "") },
      el("div", { class: "who" }, el("span", { class: "user", text: name }), time),
      el("p", { class: "bubble", text: m.message }));
  }

  function scrollChat() {
    const log = $("#chat-log");
    log.scrollTop = log.scrollHeight;
  }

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

  $("#chat-general").onclick = () => navigate(paths.chat("general"));

  return { open, close: connection.close };
}
