# MangaHub — Manga & Comic Tracking System

Term project for Net-Centric Programming (IT096IU). MangaHub tracks the manga
you read, keeps your reading progress in sync across your devices, notifies
you when new chapters come out and lets readers chat. It is written in Go and
uses all five required protocols, each for the job it suits:

| Protocol  | Used for                                              | Port  | Code |
|-----------|-------------------------------------------------------|-------|------|
| gRPC      | Core service: owns the database, serves every other server; event stream | 50051 | [backend/grpcserver](backend/grpcserver) |
| HTTP      | REST API (Gin, JWT), web UI                           | 8080  | [backend/httpserver](backend/httpserver) |
| WebSocket | Real-time chat with a room per manga                  | 8080 (`/ws/chat`) | [backend/httpserver/websocket](backend/httpserver/websocket) |
| TCP       | Progress sync between a user's devices                | 9090  | [backend/tcp](backend/tcp) |
| UDP       | Chapter release notifications with acknowledgements   | 9091  | [backend/udp](backend/udp) |

```
   CLI / browser                                    ┌──────────────────────────┐
 ────────────────                                   │ gRPC core (grpc-server)  │
  HTTP + WebSocket ──► api-server  ──gRPC calls──►  │  Auth, Manga, Library    │
  TCP (JSON lines) ──► tcp-server  ──gRPC calls──►  │  services ── SQLite      │
  UDP datagrams    ──► udp-server  ◄─event stream─  │  EventService (stream)   │
  gRPC (direct)    ─────────────────────────────►   └──────────────────────────┘
```

The gRPC core is the only program that opens the SQLite database. The HTTP,
TCP and UDP servers call it for every read and write, and each keeps an
`EventService.Subscribe` stream open to hear about changes: when a user's
progress changes (from any protocol) the TCP server pushes it to all of that
user's devices; when an admin releases a chapter, the UDP server notifies the
followers and the chat announces it. See [docs/architecture.md](docs/architecture.md).

## Remaining assignment work

The CLI and browser exercise real HTTP, TCP, UDP, WebSocket and gRPC connections.
The seed contains 182 distinct manga across 32 genres. The items below are still
open under the [student specification v3.0](IT096IIU_MangaHub_Project_Student.pdf).

- [ ] **Go terminal interface (F01–F05, pp. 1–4).** Build a keyboard-driven
  `tview` client for login and registration, manga search and details, library
  and progress, room chat, notifications, and connection status/help. Dispatch
  incoming network events through the UI event loop so the user can keep typing.
  Document separate launch commands for the TUI, Gin backend and gRPC catalog.
- [ ] **SQLite ownership (F01, F03, pp. 3–5).** Move accounts and library progress
  from the gRPC core to Gin's SQLite database. Keep manga in the catalog service's
  database. Verify that accounts, library entries and chapter counts survive restarts.
- [ ] **Progress ordering and delivery (F03, pp. 3–5).** Persist a server-side
  `version` that increases for each update to a library entry. Enforce
  `0 <= current_chapter <= total_chapters`, including when the total is zero.
  After a successful write, push the update only to the user's other sessions.
  Revise [TC-TCP-08](tests/e2e/tcp_test.go), which currently expects the sender
  to receive its own update. Verify that a second TUI updates without refresh
  and a different account receives no event.
- [ ] **Catalog RPC and seed (F02, F04, F06, pp. 3–4).** Add the required
  `UpdateChapters` unary RPC alongside `SearchManga` and `GetManga`, regenerate
  the Go stubs and have Gin call it on an admin release. The current contract
  exposes `ReleaseChapter`. Import seed data only when the catalog is empty.
  [Catalog contract](proto/manga.proto) · [Startup code](backend/grpcserver/bootstrap.go)
- [ ] **Live verification (pp. 6–7).** Demonstrate UDP alerts inside two
  subscribed TUIs, room isolation and disconnect handling in WebSocket chat,
  and a bounded HTTP error in the TUI when the catalog is stopped. Record
  expected and observed results for the report.
- [ ] **Submission (pp. 6–8).** Write the English `REPORT.pdf` (4–5 pages of
  main content) with the architecture, protocol choices, two end-to-end flows,
  test evidence, a real defect and retest, limitations, individual contributions
  and three AI-assisted interactions, including a verification decision. Add a
  sample configuration such as `.env.example` with placeholder values. Package
  the source, stubs, seed, schema, tests, run guide and report as `GroupXX_MangaHub.zip`.

Redis caching (F07) is optional.

## Requirements

- Go 1.26 or newer (`go version`). No C compiler is needed: the SQLite driver
  ([modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)) is pure Go.
- Optional: Docker, to run each server in its own container.
- Optional: `protoc` with `protoc-gen-go` and `protoc-gen-go-grpc`, only to
  change a schema in [proto/](proto). See [how to regenerate the Go code](docs/api.md#regenerating-the-go-contract).

## Quick start

All commands run from this folder.

```sh
go run ./cmd/mangahub server start      # every server in one process (Ctrl+C stops them)
```

Open http://localhost:8080/ui/ for the web UI, or use the CLI in a second terminal:

```sh
go build -o bin/ ./cmd/...              # Windows: produces bin\mangahub.exe, ...
bin/mangahub server status              # are all five services up?
bin/mangahub auth register --username alice --email alice@example.com
bin/mangahub manga search "one piece"
bin/mangahub library add --manga-id one-piece --status reading
bin/mangahub progress update --manga-id one-piece --chapter 1095
```

On first start the core creates `mangahub.db`, loads the manga in
[data/](data) and creates the admin account `admin` / `admin123`.

### Running the servers separately

To run the four network servers independently, start each command in its own terminal.

```sh
go run ./cmd/grpc-server
go run ./cmd/api-server
go run ./cmd/tcp-server
go run ./cmd/udp-server
```

Or with Docker: `docker compose up --build` (one container per server, the
database on a volume).

### Without make (Windows PowerShell)

| Makefile target | PowerShell |
|-----------------|------------|
| `make run`      | `go run ./cmd/mangahub server start` |
| `make build`    | `go build -o bin/ ./cmd/...` |
| `make test`     | `go vet ./... ; go test ./...` |
| `make acceptance` | `powershell -ExecutionPolicy Bypass -File scripts\run-tests.ps1` |
| `make data`     | `go run ./cmd/mangadex-import -count 100 -out data/mangadex.json` |

## Using the CLI

`mangahub <command> <subcommand> [flags]` — `mangahub help` lists everything.
Two users on one computer use profiles: `mangahub -p bob auth login --username bob`.

| Command | Protocol | What it does |
|---------|----------|--------------|
| `auth register / login / logout / status` | HTTP | Accounts; the token is saved in `~/.mangahub/<profile>.json` |
| `manga search <q> [--genre --status]`, `manga list`, `manga info <id>` | HTTP | Browse the catalog |
| `library add / list / update / remove` | HTTP | Your reading list |
| `progress update --manga-id <id> --chapter <n>` | HTTP | Saves progress; your synced devices see it |
| `sync connect` | TCP | Stay connected and print progress updates from your other devices live |
| `sync push --manga-id <id> --chapter <n>` | TCP | Send progress over the TCP connection |
| `notify subscribe [--all]`, `notify test` | UDP | Receive chapter release notifications |
| `chat join [--manga-id <id>]`, `chat send`, `chat history` | WebSocket | Chat; `/help` inside the chat lists `/users`, `/pm`, `/manga`, ... |
| `grpc manga get / search`, `grpc progress update`, `grpc library list` | gRPC | Call the core directly |
| `admin release --manga-id <id>` | HTTP → gRPC → UDP | Admin: publish the next chapter |
| `server start / status` | all | Run every server, or check that each one answers |

A full walkthrough for the live demo is in [docs/demo.md](docs/demo.md).

## Configuration

Servers read environment variables ([backend/config](backend/config/config.go)):

| Variable | Default | Meaning |
|----------|---------|---------|
| `MANGAHUB_GRPC_LISTEN` | `:50051` | gRPC core listen address |
| `MANGAHUB_CORE_ADDR` | `localhost:50051` | where the other servers reach the core |
| `MANGAHUB_HTTP_ADDR` | `:8080` | REST API, WebSocket and web UI |
| `MANGAHUB_TCP_ADDR` | `:9090` | TCP sync server |
| `MANGAHUB_UDP_ADDR` | `:9091` | UDP notification server |
| `MANGAHUB_DB_PATH` | `mangahub.db` | SQLite file (core only) |
| `MANGAHUB_DATA_DIR` | `data` | manga JSON files loaded on start |
| `MANGAHUB_JWT_SECRET` | `mangahub-dev-secret` | shared by every server; **change it outside a demo** |
| `MANGAHUB_ADMIN_USER` / `MANGAHUB_ADMIN_PASSWORD` | `admin` / `admin123` | admin created on first start |
| `MANGAHUB_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

The CLI keeps its server addresses in its profile: `mangahub config show`,
`mangahub config set http_url http://192.168.1.10:8080`.

## Manga data

| Source | File | How |
|--------|------|-----|
| Manual entry | [data/manga.json](data/manga.json) | 82 series: 27 shounen, 19 shoujo, 19 seinen, 17 josei. Chapter counts of ongoing series are approximate. |
| MangaDex API | [data/mangadex.json](data/mangadex.json) | 100 more series from the public API: `go run ./cmd/mangadex-import` |
| Scraping practice | [data/practice/quotes.json](data/practice/quotes.json) | quotes.toscrape.com and httpbin.org: `go run ./cmd/scrape-practice` (not loaded into the catalog) |

Every `data/*.json` file is loaded on start; ids already in the database are
skipped, so restarts keep runtime changes such as released chapters. A test
([pkg/catalogseed/seed_test.go](pkg/catalogseed/seed_test.go)) fails if a data
file has an invalid entry.

## Tests

```sh
go test ./...
powershell -ExecutionPolicy Bypass -File scripts\run-tests.ps1   # everything + CLI checks, writes test-report.txt
```

[docs/testcases.md](docs/testcases.md) lists every numbered case (TC-AUTH-01 ... and CLI-01 ...) and how to run one area.

- [tests/e2e](tests/e2e): 138 numbered acceptance cases grouped by feature and protocol, using real servers on temporary ports.
- [scripts/cli-smoke-test.ps1](scripts/cli-smoke-test.ps1): runs 50 real `mangahub` CLI commands against freshly started servers.
- [backend/grpcserver](backend/grpcserver/core_test.go): every gRPC method through a real gRPC connection, including auth, validation and event replay.
- [pkg/catalogseed](pkg/catalogseed/seed_test.go), [backend/auth](backend/auth/auth_test.go), [pkg/utils](pkg/utils/validate_test.go): data files, tokens, passwords, validation.

## Project structure

```text
frontend/
  frontend/web/static/          browser UI with auth, manga, library and chat features
  cli/                 terminal commands and output
    api/               REST operations and Go response types by feature
backend/
  httpserver/          Gin server, root router and health endpoint
    auth/              routes.go, handler.go, dto.go, mapper.go and JWT middleware
    manga/             catalog HTTP routes, handlers and JSON representation
    library/           reading list and progress HTTP API
    websocket/         chat connection lifecycle and rooms
  grpcserver/          gRPC registration, startup and request interceptors
    auth/ manga/ library/ events/   implementations of the four gRPC services
    internal/storage/              SQLite schema and queries used by these services
  tcp/ udp/            progress sync and chapter notifications
  auth/ config/        shared token verification, passwords and server settings
  eventstream/         reconnect and replay for the three event subscribers
cmd/                   executable entry points and data import tools
proto/                 source contracts by gRPC service
gen/mangahubpb/        generated protobuf messages, clients and server interfaces
pkg/                   gRPC client, protocol models, seed loader and utilities
tests/e2e/             cross-server acceptance tests
data/                  seed catalogs
docs/                  API, architecture, protocols and demo
```

To trace a login, start with the [web form](frontend/web/static/auth/view.js),
then open the [web API call](frontend/web/static/auth/api.js), the
[Gin auth package](backend/httpserver/auth), the [gRPC auth service](backend/grpcserver/auth/service.go)
and the [SQLite account queries](backend/grpcserver/internal/storage/user/accounts.go).

The assignment places user and library data on the Gin backend and manga in a
separate catalog service. This implementation stores all three in the gRPC
core's SQLite database. See the [assignment requirements](README.requirements.vi.md).

## Bonus features

| Feature (spec) | Where |
|----------------|-------|
| gRPC streaming — server-side stream for real-time updates | `EventService.Subscribe`, with replay of missed events after a reconnect |
| WebSocket room management — a chat room per manga | [backend/httpserver/websocket/hub.go](backend/httpserver/websocket/hub.go) |
| UDP delivery confirmation — acks and retries | [backend/udp/delivery.go](backend/udp/delivery.go) |
| Health checks for all services | `GET /health`, gRPC health service, TCP/UDP ping, `mangahub server status` |
| Graceful shutdown for all servers | Ctrl+C: TCP clients get `bye`, gRPC streams close, HTTP drains |
| Docker Compose multi-service setup | [Dockerfile](Dockerfile), [docker-compose.yml](docker-compose.yml) |
| Environment configuration | [backend/config](backend/config/config.go) |
| Input sanitization | validation in the core, length limits, parameterized SQL, escaped output in the web UI |

## Documentation

- [docs/architecture.md](docs/architecture.md) — components, data flows, database, concurrency, failure handling
- [docs/api.md](docs/api.md) — REST endpoints and gRPC services
- [docs/protocols.md](docs/protocols.md) — TCP, UDP and WebSocket message formats
- [docs/demo.md](docs/demo.md) — demo script
