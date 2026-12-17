# Architecture

## Components

```
                     ┌──────────────────────── backend (cmd/backend) ─────────────────────────┐
  TUI ── HTTP ──────►│ Gin  /api/auth, /api/manga, /api/library, /api/admin, /api/health :8080 │
      ── WebSocket ─►│      /ws chat rooms (hub goroutine)                                     │
      ── TCP ───────►│ TCP progress sync, JSON lines                                     :9090 │
      ◄─ UDP ──────►│ UDP chapter notifications, acks + resend                          :9091 │
                     │                                                                         │
                     │ core: AuthService, LibraryService, ReleaseChapter     event bus (Broker)│
                     │ mangahub.db: users, user_library, reading_history                       │
                     └───────────────────────────────┬─────────────────────────────────────────┘
                                                     │ gRPC, deadline MANGAHUB_CATALOG_TIMEOUT (3 s)
                                                     ▼
                     ┌──────────── Catalog Service (cmd/catalog) :9092 ──────────┐
                     │ MangaService: SearchManga, GetManga, RelatedManga,        │
                     │               UpdateChapters (service/admin token only)   │
                     │ catalog.db: manga        seed from data/*.json when empty │
                     └───────────────────────────────────────────────────────────┘
```

| Program | Package | Owns |
|---------|---------|------|
| Catalog Service | [backend/catalog](../backend/catalog) | the `manga` table in `catalog.db` |
| Backend | [backend/app](../backend/app) wires [core](../backend/core), [httpserver](../backend/httpserver), [tcp](../backend/tcp), [udp](../backend/udp) | users, libraries, progress versions, reading history in `mangahub.db` |
| TUI | [frontend/tui](../frontend/tui) | nothing; it is a client of the backend |

The backend is one process: the HTTP, TCP and UDP servers share the core and
its event bus by plain function calls, with plain Go types
([backend/core/types.go](../backend/core/types.go)). Each edge verifies the
JWT once (HTTP middleware, TCP `auth`, WebSocket `join`) and passes the
verified claims down in the context. The only network call between servers
is backend → catalog over gRPC, and [proto/manga.proto](../proto/manga.proto)
is the only `.proto` file.

The library stores manga ids only. Titles and chapter counts come from the
catalog when needed: the library list looks them up 8 at a time, and a
progress update reads the manga to check the chapter range. Search and
manga pages attach the caller's entries from the database alone
(`LibraryService.Entries`), since they already hold the manga.

### Where to make changes

| Change | Files |
|--------|-------|
| A catalog RPC | [proto/manga.proto](../proto/manga.proto), `make proto`, [backend/catalog/service.go](../backend/catalog/service.go) |
| Catalog queries | [backend/catalog/store.go](../backend/catalog/store.go) |
| Library rules (chapter range, statuses) | [backend/core/library.go](../backend/core/library.go), [backend/core/validation.go](../backend/core/validation.go) |
| A REST route | [backend/httpserver/routes.go](../backend/httpserver/routes.go) and the feature package |
| TCP / UDP messages | [pkg/models](../pkg/models), [backend/tcp](../backend/tcp), [backend/udp](../backend/udp) |
| A TUI screen | [frontend/tui](../frontend/tui); network clients in [frontend/tui/client](../frontend/tui/client) |

## Data flows

### Progress update reaches the user's other sessions (TCP)

```
TUI A (session s1)              backend                                   TUI B (session s2)
  PUT /api/library/one-piece/progress  {"current_chapter":42}
  X-Mangahub-Session: s1 ──────►  GetManga over gRPC (deadline) → check 0 ≤ 42 ≤ total
                                  UPDATE user_library ... version = version + 1
                                  publish PROGRESS_UPDATED {version, origin=s1}
  ◄── 200 {..., "version": 2}     TCP server: every session of the user except s1
                                  ── {"type":"progress_updated","version":2,...} ──────►
                                                                    applies it if version is newer
```

The SQLite write happens first; the event is published only after it
succeeds. The session that made the change already has the answer, so it is
skipped (`origin_session`). A change made over TCP (`{"type":"progress"}`)
gets `progress_saved` back on that connection and is pushed to the others the
same way. Clients keep the highest version they saw, so a late or repeated
push never moves the chapter backwards. Other users never receive it.

### Chapter release (UDP)

```
admin (TUI key r)  POST /api/admin/manga/one-piece/release
backend core:      GetManga → UpdateChapters(total + 1) over gRPC with a service token
                   followers = library entries of the manga that are not dropped
                   publish CHAPTER_RELEASED {manga, chapter, user_ids}
UDP server:        {"type":"new_chapter",...} to every subscribed client of a follower
                   (or subscribed with all=true); resent every second until acked, 3 tries
WebSocket:         system message in the manga's room and in #general; web bell (/ws/notify)
```

### Event bus

[backend/core/broker.go](../backend/core/broker.go) numbers events and keeps
the last 256. `Follow` runs a subscriber in its own goroutine with a buffered
channel; a subscriber that falls behind is cut off and resumes from the last
sequence it saw, so the bus never waits for a slow consumer. HTTP (chat
announcements), TCP and UDP are the three subscribers.

## Databases

`catalog.db` ([backend/catalog/store.go](../backend/catalog/store.go)):

```sql
manga (id TEXT PK, title, author, genres JSON-text, status, total_chapters,
       description, cover_url, ...)
```

`mangahub.db` ([backend/core/store/db.go](../backend/core/store/db.go)):

```sql
users           (id PK, username UNIQUE NOCASE, email UNIQUE NOCASE, password_hash, role, created_at)
user_library    (user_id → users.id, manga_id, status, current_chapter CHECK (>= 0),
                 rating, version, updated_at, PRIMARY KEY (user_id, manga_id))
reading_history (user_id → users.id, manga_id, chapter_id, chapter, read_at)
```

Both run SQLite in WAL mode with a busy timeout, foreign keys on and
parameterized queries only ([backend/internal/sqlitedb](../backend/internal/sqlitedb/sqlitedb.go)).
The catalog loads `data/*.json` only when its table is empty, so a restart
keeps released chapters.

Validation: username 3–30 `[A-Za-z0-9_]`, password 8–72 chars with a letter
and a digit, email format, chapter `0 ≤ current_chapter ≤ total_chapters`
(also when the total is 0), rating 0–10, statuses `plan_to_read`, `reading`,
`completed`, `on_hold`, `dropped`. Starting a planned manga moves it to
`reading`; reaching the last chapter of a finished series marks it `completed`.
Login answers the same 401 for an unknown user and a wrong password.

## Concurrency

| Part | Model |
|------|-------|
| catalog | gRPC runs each call in its own goroutine; SQLite serializes writes |
| HTTP | a goroutine per request (Gin); a request's catalog calls share a 5 s budget and each has the catalog deadline |
| TCP | per connection: a read goroutine and a writer goroutine draining a buffered queue; a client that does not read is disconnected rather than blocking others; at most 100 connections |
| UDP | one read loop; a goroutine resends unacknowledged notifications and expires clients that stop pinging (90 s) |
| WebSocket | one hub goroutine owns the rooms (register, unregister, broadcast channels); each client has a read pump and a write pump with ping/pong |
| TUI | tview's event loop owns every widget; HTTP calls and the TCP, UDP and WebSocket readers run in goroutines and hand changes to the loop with `QueueUpdateDraw` |

## Failure handling

| Failure | Behaviour |
|---------|-----------|
| Catalog down or slow | Calls fail after the deadline (3 s). Search and details answer `503 the catalog service is unavailable, try again shortly`; `/api/health` answers 503 `degraded`; the TUI status bar turns red. Login, chat in `general` and the library list (ids instead of titles) keep working. The next call after the catalog returns succeeds. |
| Backend restarts | TUI's TCP connection reconnects every 2 s and reloads the library; UDP re-subscribes every 30 s; chat reconnects when a room is picked |
| Database error | Logged with details; the client gets a generic "internal error" |
| Bad or expired token | `401`; TCP, UDP and WebSocket send an error and close |
| TCP client silent > 90 s, or too slow | Disconnected and removed |
| UDP notification lost | Resent every second, up to 3 times; the client drops duplicates by id |
| Shutdown (Ctrl+C) | HTTP drains for 5 s; TCP clients receive `{"type":"bye"}`; chat clients get a close frame; gRPC stops gracefully |

## Logging

Both servers log with `log/slog` (`service=catalog|backend`, `part=http|tcp|udp`):
each RPC with its status code and duration, each HTTP request, connections,
broadcasts, retries and errors. `MANGAHUB_LOG_LEVEL=debug` adds health checks
and acks.
