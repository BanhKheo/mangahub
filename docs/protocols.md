# Protocol reference: TCP, UDP and WebSocket

All three use JSON objects with a `type` field. Timestamps are Unix seconds.
The Go types are in [tcp_messages.go](../pkg/models/tcp_messages.go),
[udp_messages.go](../pkg/models/udp_messages.go), and [chat_messages.go](../pkg/models/chat_messages.go).
The protocols share the small reply and envelope types in [messages.go](../pkg/models/messages.go).

## TCP progress sync (port 9090)

One JSON object per line (`\n`-terminated), in both directions.

1. Connect. Within 10 s send `auth` with your JWT. (`ping` is answered before
   auth, for health checks; anything else closes the connection.)
2. The server answers `welcome`, or `error` and closes.
3. Send `ping` at least every 90 s (the TUI and the CLI ping every 30 s) or you are disconnected.

| Direction | Message |
|-----------|---------|
| → | `{"type":"auth","token":"eyJ...","device":"laptop"}` |
| ← | `{"type":"welcome","session_id":"sess_1a2b3c4d5e6f","user_id":2,"username":"alice","device":"laptop","devices":2}` |
| → | `{"type":"progress","manga_id":"one-piece","chapter":1096}` — optional `"status"` |
| ← | `{"type":"progress_saved","user_id":2,"username":"alice","manga_id":"one-piece","manga_title":"One Piece","chapter":1096,"total_chapters":1160,"status":"reading","version":4,"source":"tcp:laptop","timestamp":1790873600}` — to the sender only |
| ← | `{"type":"progress_updated", ...same fields...}` — pushed to the user's *other* sessions after any saved change (TCP or HTTP) |
| → | `{"type":"status"}` |
| ← | `{"type":"status","session_id":"...","device":"laptop","devices":2,"connected_at":...,"messages_sent":5,"messages_received":3}` |
| → / ← | `{"type":"ping"}` / `{"type":"pong"}` |
| ← | `{"type":"error","message":"chapter 5000 is out of range for One Piece, valid range: 0-1160"}` |
| ← | `{"type":"bye","message":"server shutting down"}` before the server closes |

A `progress` message is saved with the same library service as the HTTP API.
The sender gets `progress_saved`; the user's other sessions get
`progress_updated`, only after the SQLite write succeeded. An HTTP client
that sends its TCP session id in `X-Mangahub-Session` is skipped the same
way. Other users never receive it. `version` grows by one per saved change:
a client applies an update only if its version is newer than what it shows.

Try it by hand:

```sh
# PowerShell users: use WSL or the CLI (mangahub sync connect)
nc localhost 9090
{"type":"auth","token":"<paste token>","device":"netcat"}
```

## UDP notifications (port 9091)

One JSON object per datagram.

| Direction | Message |
|-----------|---------|
| → | `{"type":"subscribe","token":"eyJ...","all":false}` — `all: true` = every release, not only manga in your library (`register` is accepted too) |
| ← | `{"type":"subscribed","message":"alice subscribed to chapter releases of manga in your library"}` |
| ← | `{"type":"new_chapter","id":"n12","manga_id":"one-piece","manga_title":"One Piece","chapter":1161,"message":"One Piece chapter 1161 is out!","timestamp":1790873600}` |
| → | `{"type":"ack","id":"n12"}` |
| → | `{"type":"test"}` — the server sends you a `"type":"test"` notification |
| → / ← | `{"type":"ping"}` / `{"type":"pong"}` |
| → / ← | `{"type":"unsubscribe"}` / `{"type":"unsubscribed"}` (`unregister` is accepted too) |
| ← | `{"type":"error","message":"subscription failed: invalid or expired token"}` |

Delivery: a notification without an ack is sent again every second, up to 3
times; clients drop duplicates by `id`. A client that misses 3 notifications
in a row is removed. Subscriptions expire after 90 s without a datagram from
the client; the TUI and the CLI subscribe again every 30 s (which also
restores the subscription after a backend restart). A session that is not
subscribed gets nothing.

## WebSocket chat (ws://localhost:8080/ws, also /ws/chat)

Text frames with one JSON object each. The first frame must be `join` (within
10 s). Rooms: `general` or a manga id (one room per manga), which the
backend checks with the catalog; messages never leave their room. The server keeps
the last 50 messages of each room in memory and pings every 25 s.

| Direction | Message |
|-----------|---------|
| → | `{"type":"join","token":"eyJ...","room":"one-piece"}` — room optional, default `general` |
| ← | `{"type":"joined","room":"one-piece","users":[{"username":"alice","room":"one-piece"}],"history":[...]}` |
| → | `{"type":"message","message":"Great chapter!"}` (max 500 characters) |
| ← | `{"type":"message","room":"one-piece","user_id":2,"username":"alice","message":"Great chapter!","timestamp":...}` — to everyone in the room, sender included |
| ← | `{"type":"system","room":"one-piece","message":"bob joined the chat","timestamp":...}` — joins, leaves, chapter releases |
| → | `{"type":"switch","room":"general"}` — answered with `joined` |
| → | `{"type":"users"}` → `{"type":"users","users":[{"username":"alice","room":"one-piece"}, ...]}` (all rooms) |
| → | `{"type":"history","room":"general"}` → `{"type":"history","room":"general","messages":[...]}` |
| → | `{"type":"pm","to":"bob","message":"hi"}` → `{"type":"pm","username":"alice","to":"bob","message":"hi",...}` to bob and to the sender |
| ← | `{"type":"error","message":"message too long (max 500 characters)"}` |

A `join` with a bad token or an unknown room gets an `error` frame and a close
frame. Later mistakes (unknown room in `switch`, offline `pm` recipient) only
get an `error` frame.
