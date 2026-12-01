# Architecture

## Components

```
                        ┌────────────────────────────────────────────┐
                        │ gRPC core  (cmd/grpc-server, :50051)       │
                        │  AuthService     Register, Login           │
                        │  MangaService    SearchManga, GetManga,    │
                        │                  ReleaseChapter (admin)    │
                        │  LibraryService  Get/Add/Update/Remove     │
                        │  EventService    Subscribe (stream)        │
                        │  grpc.health.v1, reflection                │
                        │        │                                   │
                        │     SQLite (users, manga, user_progress)   │
                        └───▲────────────▲─────────────▲─────────────┘
              unary calls + │ event      │             │ event stream
              event stream  │ stream     │             │
        ┌───────────────────┴──┐  ┌──────┴──────────┐  ┌┴────────────────┐
        │ api-server :8080     │  │ tcp-server :9090│  │ udp-server :9091│
        │ REST (Gin) + JWT     │  │ JSON lines      │  │ JSON datagrams  │
        │ WebSocket chat hub   │  │ per-user fan-out│  │ acks + retries  │
        │ web UI (/ui/)        │  │                 │  │                 │
        └──────▲───────────────┘  └──────▲──────────┘  └──────▲──────────┘
               │ HTTP / WS               │ TCP                │ UDP
        browser, CLI               CLI "sync connect"     CLI "notify subscribe"
```

The CLI also calls the core directly over gRPC (`mangahub grpc ...`).

### Where to make changes

| Change | Start here |
| --- | --- |
| Login form and request | The [view](../frontend/web/static/auth/view.js) reads the form and displays feedback. The [auth API](../frontend/web/static/auth/api.js) sends the credentials using the [HTTP transport](../frontend/web/static/api/http.js). |
| HTTP login endpoint | The [root router](../backend/httpserver/routes.go) mounts each feature. The [auth routes](../backend/httpserver/auth/routes.go) bind the URL, the [handler](../backend/httpserver/auth/handler.go) calls the gRPC client, the [DTOs](../backend/httpserver/auth/dto.go) define JSON fields, and the [mapper](../backend/httpserver/auth/mapper.go) builds the response. Manga and library follow the same layout. |
| gRPC login and persistence | [AuthService contract](../proto/auth.proto) → [service registration](../backend/grpcserver/server.go) → [credential checks and token issuance](../backend/grpcserver/auth/service.go) → [account queries](../backend/grpcserver/internal/storage/user/accounts.go). |
| Common HTTP behavior | [RPC forwarding](../backend/httpserver/internal/httpx/rpc.go) sets deadlines, forwards JWTs and maps gRPC status codes. [Auth middleware](../backend/httpserver/auth/middleware.go) checks incoming tokens. |
| CLI | [Terminal commands](../frontend/cli) handle flags and output. The [REST client](../frontend/cli/api) implements typed HTTP operations. The [launcher](../cmd/mangahub/server_start.go) starts the servers. |
| SQLite schema | The [schema](../backend/grpcserver/internal/storage/database/sqlite.go) and [repositories](../backend/grpcserver/internal/storage) are private to the gRPC server. The Go compiler enforces this import boundary. |
| Other protocols | The HTTP server hosts the [WebSocket hub](../backend/httpserver/websocket). The [TCP server](../backend/tcp) handles progress sync. The [UDP server](../backend/udp) delivers release notifications. All three use the same [event subscription loop](../backend/eventstream/subscription.go). |

For a progress update, follow the [web library API](../frontend/web/static/library/api.js)
through the [HTTP handler](../backend/httpserver/library/handler.go) to
[LibraryService.UpdateProgress](../backend/grpcserver/library/service.go).
It writes through the [library repository](../backend/grpcserver/internal/storage/user/library.go)
and publishes an event that the [TCP server](../backend/tcp/progress.go) broadcasts.

**Why one core owns the database.** Every write goes through the same
validation code, and the core knows about every change, so it can publish one
event stream that the other servers follow. The other servers stay stateless
apart from their open connections, which is what lets each one restart, or
start before the core, without losing data.

**Authentication.** The core issues HS256 JWTs (24 h) at register and login.
All servers share `MANGAHUB_JWT_SECRET`, so the HTTP, TCP, UDP and WebSocket
servers verify tokens locally and reject bad ones before any network call.
They then forward the user's token to the core, which verifies it again in a
gRPC interceptor ([backend/grpcserver/interceptors.go](../backend/grpcserver/interceptors.go)).
Servers that subscribe to events mint short-lived tokens with the `service`
role; users cannot open the event stream.

## Data flows

### Progress update reaches every device (UC-006, UC-008)

```
phone (TCP)        tcp-server            core               api-server     laptop (TCP)
    │ {"type":"progress",...}│              │                     │              │
    │───────────────────────►│ UpdateProgress (user's token)      │              │
    │                        │─────────────►│ validate, UPDATE    │              │
    │                        │              │ publish PROGRESS_UPDATED (seq n)   │
    │                        │◄── event ────┤──── event ─────────►│ (ignored)    │
    │◄── {"type":"progress"} ┤ Broadcast chan → every conn of the user ─────────►│
```

The same happens when the update comes from HTTP (`PUT /users/progress`), the
web UI or a direct gRPC call: whoever changes the progress, the TCP server
learns it from the event stream. The `source` field says where it came from
(`tcp:phone`, `http:web`, `grpc:cli`).

### Chapter release (UC-010)

```
admin ── POST /manga/:id/release ──► api-server ── ReleaseChapter ──► core
core: total_chapters + 1, finds followers (library entries not dropped),
      publishes CHAPTER_RELEASED {manga, chapter, user_ids}
udp-server: sends a notification to every registered client whose user is a
            follower (or registered with "all"), resends until acked (3 tries)
api-server: posts a system message in the manga's chat room and in #general
```

### Event stream and missed events

The core's broker ([backend/grpcserver/events/broker.go](../backend/grpcserver/events/broker.go))
numbers events and keeps the last 256. A subscriber that loses its stream (core
restart, network problem) reconnects with backoff (1 s → 10 s) and sends the
last sequence number it saw; the core replays what it still has. A subscriber
that cannot keep up is disconnected instead of slowing the core down, and
catches up the same way.

## Database

```sql
users         (id INTEGER PK, username UNIQUE NOCASE, email UNIQUE NOCASE,
               password_hash, role, created_at)
manga         (id TEXT PK, title, author, genres JSON-text, status,
               total_chapters, description, cover_url)
user_progress (user_id → users.id, manga_id → manga.id, current_chapter,
               status, rating, updated_at, PRIMARY KEY (user_id, manga_id))
```

Foreign keys are enforced (`ON DELETE CASCADE`). The schema is in
[backend/grpcserver/internal/storage/database/sqlite.go](../backend/grpcserver/internal/storage/database/sqlite.go). SQLite runs in WAL mode
with a busy timeout and immediate transactions, so readers do not block and
concurrent writers wait instead of failing. All queries are parameterized;
genre filtering uses SQLite's `json_each` over the genres array.

Validation lives in the core: username 3–30 `[A-Za-z0-9_]`, password 8+ chars
with a letter and a digit, email format, chapter within `0..total_chapters`,
rating 0–10, known statuses. Starting a planned manga moves it to `reading`;
reaching the last chapter of a finished series marks it `completed`.

## Concurrency

| Server | Model |
|--------|-------|
| core | gRPC runs each call in its own goroutine; the broker is a mutex-protected fan-out with a buffered channel per subscriber |
| tcp-server | one goroutine per connection reads; a writer goroutine per connection drains a buffered send queue; a broadcast goroutine reads the `Broadcast` channel. A client that does not read is disconnected rather than blocking others. Max 100 connections (spec: 20–30) |
| udp-server | one read loop; a maintenance goroutine resends unacknowledged notifications and expires clients that stop pinging (90 s) |
| websocket | one hub goroutine owns the rooms (`Register`, `Unregister`, `Broadcast` channels, as in the spec); each client has a read pump and a write pump with ping/pong keepalive |
| api-server | Gin handlers per request; each call to the core has a 5 s timeout |

## Failure handling

| Failure | Behavior |
|---------|----------|
| Core down | HTTP answers `503` with a clear message and `/health` reports `degraded`; TCP/UDP/chat stay up; event streams reconnect when the core returns |
| Database error | Logged with details; the client gets a generic "internal error" |
| Bad or expired token | `401` / gRPC `Unauthenticated` / TCP, UDP and WS error message, connection closed |
| TCP client silent > 90 s, or slow reader | Disconnected and removed from the list |
| UDP notification lost | Resent every second, up to 3 times; a client that misses 3 notifications in a row is removed |
| WebSocket drops | Browser client reconnects every 3 s and gets the room history again |
| Shutdown (Ctrl+C) | gRPC health switches to NOT_SERVING, streams close, calls get 5 s; HTTP drains for 5 s; TCP clients receive `{"type":"bye"}`; chat clients get a close frame |

## Logging

Every server logs with `log/slog` (`service=grpc|http|tcp|udp`): each gRPC
call with its status code and duration, each HTTP request, connections and
disconnections, broadcasts, retries and errors. Set `MANGAHUB_LOG_LEVEL=debug`
for health checks and acks too.
