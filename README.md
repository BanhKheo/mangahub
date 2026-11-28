# MangaHub — Manga & Comic Tracking System

Term project for Net-Centric Programming (IT096IU). MangaHub tracks the manga
you read, keeps your reading progress in sync across your devices, notifies
you when new chapters come out and lets readers chat. It is written in Go and
uses all five required protocols, each for the job it suits:

| Protocol  | Used for                                              | Port  | Code |
|-----------|-------------------------------------------------------|-------|------|
| gRPC      | Core service: owns the database, serves every other server; event stream | 50051 | [internal/core](internal/core) |
| HTTP      | REST API (Gin, JWT), web UI                           | 8080  | [internal/api](internal/api) |
| WebSocket | Real-time chat with a room per manga                  | 8080 (`/ws/chat`) | [internal/websocket](internal/websocket) |
| TCP       | Progress sync between a user's devices                | 9090  | [internal/tcp](internal/tcp) |
| UDP       | Chapter release notifications with acknowledgements   | 9091  | [internal/udp](internal/udp) |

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

## Requirements

- Go 1.26 or newer (`go version`). No C compiler is needed: the SQLite driver
  ([modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)) is pure Go.
- Optional: Docker, to run each server in its own container.
- Optional: `protoc` with `protoc-gen-go` and `protoc-gen-go-grpc`, only to
  change [proto/mangahub.proto](proto/mangahub.proto). The generated code is
  committed in [gen/mangahubpb](gen/mangahubpb).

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

This is the layout of the specification: four programs that talk over the
network. Start them in four terminals (the core first, though the others wait
for it and reconnect on their own):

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

Servers read environment variables ([internal/config](internal/config/config.go)):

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
([internal/manga/seed_test.go](internal/manga/seed_test.go)) fails if a data
file has an invalid entry.

## Tests

```sh
go test ./...
powershell -ExecutionPolicy Bypass -File scripts\run-tests.ps1   # everything + CLI checks, writes test-report.txt
```

[docs/testcases.md](docs/testcases.md) lists every numbered case (TC-AUTH-01 ... and CLI-01 ...) and how to run one area.

- [internal/e2e/acceptance_test.go](internal/e2e/acceptance_test.go): 138 numbered cases across auth, manga, library, admin, TCP, UDP, WebSocket, gRPC, HTTP, concurrency and failure handling.
- [scripts/cli-smoke-test.ps1](scripts/cli-smoke-test.ps1): runs 50 real `mangahub` CLI commands against freshly started servers.
- [internal/core](internal/core/core_test.go): every gRPC method through a real gRPC connection, including auth, validation and event replay.
- [internal/e2e](internal/e2e/e2e_test.go): starts all servers on random ports and drives them over HTTP, TCP, UDP and WebSocket — progress sync across protocols, notifications with retries, chat rooms and errors.
- [internal/manga](internal/manga/seed_test.go), [internal/auth](internal/auth/auth_test.go), [pkg/utils](pkg/utils/validate_test.go): data files, tokens, passwords, validation.

## Project structure

```
cmd/
  grpc-server/      gRPC core (owns the database)
  api-server/       HTTP REST API + WebSocket chat + web UI
  tcp-server/       TCP progress sync
  udp-server/       UDP notifications
  mangahub/         CLI client; "server start" runs all of the above in one process
  mangadex-import/  MangaDex API importer
  scrape-practice/  web scraping exercise
internal/
  auth/             JWT and bcrypt
  config/           environment settings
  core/             gRPC service implementations, auth interceptor, event broker
  coreclient/       gRPC client used by the other servers and the CLI
  api/              Gin handlers and middleware
  tcp/ udp/ websocket/  the protocol servers
  manga/ user/      database access
  e2e/              end-to-end tests
pkg/
  models/           manga format and the TCP / UDP / WebSocket messages
  database/         SQLite schema
  utils/            validation, logging
proto/              Protocol Buffer definitions
gen/mangahubpb/     generated gRPC code
web/static/         web UI (embedded into the binaries)
data/               manga JSON files
docs/               architecture, API and protocol reference, demo script
```

## Bonus features

| Feature (spec) | Where |
|----------------|-------|
| gRPC streaming — server-side stream for real-time updates | `EventService.Subscribe`, with replay of missed events after a reconnect |
| WebSocket room management — a chat room per manga | [internal/websocket/hub.go](internal/websocket/hub.go) |
| UDP delivery confirmation — acks and retries | [internal/udp/server.go](internal/udp/server.go) |
| Health checks for all services | `GET /health`, gRPC health service, TCP/UDP ping, `mangahub server status` |
| Graceful shutdown for all servers | Ctrl+C: TCP clients get `bye`, gRPC streams close, HTTP drains |
| Docker Compose multi-service setup | [Dockerfile](Dockerfile), [docker-compose.yml](docker-compose.yml) |
| Environment configuration | [internal/config](internal/config/config.go) |
| Input sanitization | validation in the core, length limits, parameterized SQL, escaped output in the web UI |

## Documentation

- [docs/architecture.md](docs/architecture.md) — components, data flows, database, concurrency, failure handling
- [docs/api.md](docs/api.md) — REST endpoints and gRPC services
- [docs/protocols.md](docs/protocols.md) — TCP, UDP and WebSocket message formats
- [docs/demo.md](docs/demo.md) — demo script
