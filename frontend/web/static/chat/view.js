import { chatConnection } from "./socket.js";
import { $, el, toast } from "../ui.js";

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
    pill.className = "pill " + (s === "online" ? "online" : "");
  }

  function handleChat(msg) {
    switch (msg.type) {
      case "joined":
        selectedRoom = msg.room;
        setChatState("online");
        $("#chat-room").textContent = "#" + msg.room;
        $("#chat-log").replaceChildren(...(msg.history || []).map(chatLine));
        scrollChat();
        connection.users();
        break;
      case "users":
        $("#chat-users").replaceChildren(...msg.users.map((u) => el("li", { text: u.username + (u.room !== selectedRoom ? " (#" + u.room + ")" : "") })));
        break;
      case "error":
        toast(msg.message, "error");
        break;
      default:
        $("#chat-log").append(chatLine(msg));
        scrollChat();
        if (msg.type === "system") connection.users();
    }
  }

  function chatLine(m) {
    const time = el("span", { class: "time", text: new Date(m.timestamp * 1000).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }) });
    if (m.type === "system") return el("div", { class: "line system" }, time, el("span", { text: m.message }));
    if (m.type === "pm") {
      const label = m.username === session.user.username ? "to " + m.to : "from " + m.username;
      return el("div", { class: "line pm" }, time, el("span", { class: "user", text: "(pm " + label + ")" }), el("span", { text: m.message }));
    }
    return el("div", { class: "line" }, time, el("span", { class: "user", text: m.username + ":" }), el("span", { text: m.message }));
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

  $("#chat-general").onclick = () => open("general");

  return { open, close: connection.close };
}
