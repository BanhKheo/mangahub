export function chatConnection({ session, shouldReconnect, onState, onMessage }) {
  let socket;
  let reconnect;
  let room = "general";

  function isOpen() {
    return socket?.readyState === WebSocket.OPEN;
  }

  function send(message) {
    if (isOpen()) socket.send(JSON.stringify(message));
  }

  function connect() {
    clearTimeout(reconnect);
    const protocol = location.protocol === "https:" ? "wss:" : "ws:";
    const ws = new WebSocket(protocol + "//" + location.host + "/ws/chat");
    socket = ws;
    onState("connecting");
    ws.onopen = () => send({ type: "join", token: session.token, room });
    ws.onmessage = (event) => {
      const message = JSON.parse(event.data);
      if (message.type === "joined") room = message.room;
      onMessage(message);
    };
    ws.onclose = () => {
      if (socket !== ws) return;
      socket = null;
      onState("offline");
      if (session.token) reconnect = setTimeout(() => { if (shouldReconnect()) connect(); }, 3000);
    };
  }

  return {
    open(nextRoom) {
      if (nextRoom) room = nextRoom;
      if (!socket) connect();
      else if (nextRoom && isOpen()) send({ type: "switch", room });
    },
    close() {
      clearTimeout(reconnect);
      if (socket) {
        socket.onopen = socket.onmessage = socket.onclose = null;
        socket.close();
        socket = null;
      }
      onState("offline");
    },
    isOpen,
    users: () => send({ type: "users" }),
    message: (message) => send({ type: "message", message }),
    privateMessage: (to, message) => send({ type: "pm", to, message }),
  };
}
