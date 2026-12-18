# MangaHub — Manga & Comic Tracking System

Term project for Net-Centric Programming (IT096IU), spec v3.0. MangaHub tracks
the manga you read, syncs your progress between your sessions, notifies you
of new chapters and lets readers chat. It is written in Go and runs as three
programs:

| Program | Command | What it does | Ports |
|---------|---------|--------------|-------|
| Catalog Service | `go run ./cmd/catalog` | gRPC service that owns the manga data (`catalog.db`) | 9092 (gRPC) |
| Backend | `go run ./cmd/backend` | Gin REST API + WebSocket chat, TCP progress sync, UDP notifications; owns users, libraries and history (`mangahub.db`); asks the catalog over gRPC | 8080 (HTTP, `/ws`), 9090 (TCP), 9091 (UDP) |
| TUI | `go run ./cmd/tui` | the client, built with [tview](https://github.com/rivo/tview); one per user or session | — |

```
  TUI ──HTTP /api/...──────────►┌────────── backend ───────────┐          ┌── catalog ──┐
      ──WebSocket /ws──────────►│ Gin HTTP + WS     :8080      │──gRPC───►│ MangaService│
      ──TCP JSON lines─────────►│ TCP sync          :9090      │ deadline │ :9092       │
      ◄─UDP datagrams──────────►│ UDP notify        :9091      │  3 s     │ catalog.db  │
                                │ in-process event bus         │          └─────────────┘
                                │ mangahub.db (users, library) │
                                └──────────────────────────────┘
```

Inside the backend one event bus connects the parts: a saved progress change
is pushed over TCP to the user's *other* sessions, and an admin's chapter
release is sent over UDP to followers and announced in chat. Details:
[docs/architecture.md](docs/architecture.md).

## Prerequisites

- Go 1.26 or newer (`go version`). No C compiler: the SQLite driver is pure Go.
- A terminal at least 100 columns wide for the TUI. In the VS Code terminal F1
  is taken by VS Code: use Alt+1 … Alt+5 instead of F1 … F5.
- Optional: Docker Desktop, to run the catalog and the backend in containers.
- Optional: `protoc` with `protoc-gen-go` and `protoc-gen-go-grpc`, only to
  change [proto/](proto) (`make proto`).

## Run it: three commands, three terminals

From this folder:

```sh
go run ./cmd/catalog     # terminal 1: catalog on :9092, loads data/*.json the first time
go run ./cmd/backend     # terminal 2: HTTP :8080, TCP :9090, UDP :9091
go run ./cmd/tui         # terminal 3 (and 4, 5 ... for more users)
```

Or with Docker (catalog and backend in two containers; the TUI runs on the host):

```sh
docker compose up --build -d
go run ./cmd/tui
docker compose down          # stop; add -v to also delete both databases
```

Quick local alternative: `go run ./cmd/mangahub server start` runs the catalog
and the backend in one process (still talking over gRPC).

TUI flags: `-http http://localhost:8080 -tcp localhost:9090 -udp localhost:9091 -device laptop`.

### Ports

| Port | Protocol | Server |
|------|----------|--------|
| 8080 | HTTP REST (`/api/...`), WebSocket (`/ws`), web UI (`/ui/`) | backend |
| 9090 | TCP, newline-delimited JSON | backend |
| 9091 | UDP, JSON datagrams | backend |
| 9092 | gRPC | catalog |

## Demo accounts

| User | Password | How it exists |
|------|----------|---------------|
| `admin` | `admin123` | created by the backend on first start (`MANGAHUB_ADMIN_USER` / `MANGAHUB_ADMIN_PASSWORD`) |
| `alice` (`alice@example.com`) | `alice2026` | register in the TUI login form |
| `bob` (`bob@example.com`) | `bob2026x` | register in the TUI login form |

Passwords need 8–72 characters with a letter and a digit; usernames 3–30
characters of letters, digits and `_`.

## Using the TUI

| Key | Screen |
|-----|--------|
| F1 / Alt+1 | Help and the state of every connection |
| F2 / Alt+2 | Manga search; Enter opens details: `a` add to library, `u` update chapter, `r` release a chapter (admin) |
| F3 / Alt+3 | Library: `u` chapter, `s` status, `g` reload; changes from your other sessions appear live (TCP) |
| F4 / Alt+4 | Chat rooms: `general` or a manga id (WebSocket) |
| F5 / Alt+5 | Subscribe to new-chapter notifications (UDP) |
| Ctrl+L / Ctrl+C | Log out / quit |

The status bar shows HTTP, the catalog (via `/api/health`), TCP, UDP and
WebSocket at all times. The walkthrough for the live demo is in
[docs/live-demo-script.vi.md](docs/live-demo-script.vi.md).

## Configuration

Copy [.env.example](.env.example) to `.env` (gitignored). Docker Compose reads
it; for `go run`, set the variables in your shell. Every variable has a default.

| Variable | Default | Used by |
|----------|---------|---------|
| `MANGAHUB_JWT_SECRET` | `mangahub-dev-secret` | both servers; **change it outside a demo** |
| `MANGAHUB_CATALOG_LISTEN` / `MANGAHUB_CATALOG_DB_PATH` | `:9092` / `catalog.db` | catalog |
| `MANGAHUB_DATA_DIR` | `data` | catalog (seed files) |
| `MANGAHUB_CATALOG_ADDR` / `MANGAHUB_CATALOG_TIMEOUT` | `localhost:9092` / `3s` | backend |
| `MANGAHUB_HTTP_ADDR` / `MANGAHUB_TCP_ADDR` / `MANGAHUB_UDP_ADDR` | `:8080` / `:9090` / `:9091` | backend |
| `MANGAHUB_DB_PATH` | `mangahub.db` | backend |
| `MANGAHUB_ADMIN_USER` / `MANGAHUB_ADMIN_PASSWORD` | `admin` / `admin123` | backend, first start only |
| `MANGAHUB_TUI_HTTP` / `MANGAHUB_TUI_TCP` / `MANGAHUB_TUI_UDP` | localhost defaults | TUI |
| `MANGAHUB_LOG_LEVEL` | `info` | all |

## Tests

```sh
go test ./...                                                    # about 30 s
go test -race ./...                                              # needs gcc (cgo)
powershell -ExecutionPolicy Bypass -File scripts\run-tests.ps1   # + CLI smoke test, writes test-report.txt
```

- [tests/e2e](tests/e2e): numbered acceptance cases against real servers on
  temporary ports, including catalog failure and restart, and
  [tui_test.go](tests/e2e/tui_test.go), which drives two TUIs on a simulated
  screen through login, search, add, update with TCP sync, a UDP notice and chat.
- [backend/catalog](backend/catalog/catalog_test.go), [backend/core](backend/core/core_test.go):
  catalog store and RPCs, auth, library, versions, events, catalog-down behaviour.
- [docs/testcases.md](docs/testcases.md) lists the cases.

## Project structure

```text
cmd/catalog  cmd/backend  cmd/tui   the three programs
cmd/mangahub                        older cobra CLI + "server start" (both servers in one process)
backend/catalog/      gRPC MangaService, catalog.db, seed, interceptors
backend/core/         auth, library, history, release, event bus; store/ = mangahub.db
backend/httpserver/   Gin routes (/api/...), WebSocket chat and notifications, health
backend/tcp/ backend/udp/           progress sync and chapter notifications
backend/app/          wires the backend parts into one process
frontend/tui/         tview screens; client/ = HTTP, TCP, UDP, WebSocket clients
frontend/web/ frontend/cli/         extra clients (browser UI, CLI)
proto/ gen/mangahubpb/              gRPC contracts and generated code
pkg/                  shared models, gRPC client, seed loader, utilities
tests/e2e/            acceptance tests
data/                 seed manga (data/manga.json, data/mangadex.json)
```

## Limitations

- One backend instance: the event bus is in memory, so two backends would not
  see each other's events. TCP clients reconnect after a backend restart, and
  a reconnecting session reloads its library to catch up.
- When the catalog is down, manga search and details answer 503 ("the catalog
  service is unavailable, try again shortly") after at most the timeout;
  login, the library list (titles fall back to ids) and chat in `general` keep
  working. Saving progress needs the catalog to check the chapter range.
- UDP notifications are acknowledged and resent, but a client that is offline
  when a chapter is released does not get it later.
- The admin release endpoint (`POST /api/admin/manga/:id/release`) exists for
  the demo; there is no other way to add chapters.
- Chapter counts of ongoing series in the seed data are approximate.

## Documentation

- [docs/architecture.md](docs/architecture.md): components, data ownership, flows, failures
- [docs/api.md](docs/api.md): REST endpoints and the gRPC service
- [docs/protocols.md](docs/protocols.md): TCP, UDP and WebSocket messages
- [docs/live-demo-script.vi.md](docs/live-demo-script.vi.md): live demo script (Vietnamese)
- [docs/giai-thich-project.vi.md](docs/giai-thich-project.vi.md): how the project works, step by step along the demo, with likely questions (Vietnamese)
- [postman/MangaHub-demo.postman_collection.json](postman/MangaHub-demo.postman_collection.json): Postman collection for the HTTP part of the demo (import it, then run folders 0-5)
