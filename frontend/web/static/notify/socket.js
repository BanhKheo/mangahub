// notifyConnection keeps the member's notification socket (/ws/notify)
// open: it signs in with the session token and hands every notice to
// onNotice. A lost connection is retried with a growing delay (3s up to
// 60s); a rejected token is not retried.
export function notifyConnection({ session, onNotice }) {
  let socket = null;
  let retry = 0;
  let delay = 3000;

  function connect() {
    clearTimeout(retry);
    if (!session.token || socket) return;
    const protocol = location.protocol === "https:" ? "wss:" : "ws:";
    const ws = new WebSocket(protocol + "//" + location.host + "/ws/notify");
    socket = ws;
    let rejected = false;
    ws.onopen = () => ws.send(JSON.stringify({ type: "auth", token: session.token }));
    ws.onmessage = (event) => {
      let message;
      try { message = JSON.parse(event.data); } catch { return; }
      if (message.type === "ready") delay = 3000;
      else if (message.type === "error") rejected = true;
      else onNotice(message);
    };
    ws.onclose = (event) => {
      if (socket !== ws) return;
      socket = null;
      if (rejected || event.code === 1008 || !session.token) return;
      retry = setTimeout(connect, delay);
      delay = Math.min(delay * 2, 60000);
    };
  }

  return {
    open: connect,
    close() {
      clearTimeout(retry);
      delay = 3000;
      if (socket) {
        socket.onopen = socket.onmessage = socket.onclose = null;
        socket.close();
        socket = null;
      }
    },
  };
}
