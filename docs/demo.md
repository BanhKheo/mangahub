# Demo script (TUI)

About 6 minutes of demo inside the 10-minute slot. The full Vietnamese
script, with every key press, the setup checklist and likely questions, is
[live-demo-script.vi.md](live-demo-script.vi.md). This is the short English
version for the report.

## Setup

| Window | Role | Command |
|--------|------|---------|
| T1 | Catalog Service, gRPC :9092 | `go run ./cmd/catalog` |
| T2 | Backend: HTTP/WS :8080, TCP :9090, UDP :9091 | `go run ./cmd/backend` |
| T3, T4 | alice, two sessions | `go run ./cmd/tui` |
| T5 | bob | `go run ./cmd/tui` |
| T6 | admin release | PowerShell `Invoke-RestMethod -Method Post http://localhost:8080/api/admin/manga/one-piece/release -Headers @{Authorization="Bearer $t"}` |

Or `docker compose up -d` instead of T1 and T2. Start from empty databases
(`docker compose down -v`, or delete `mangahub.db*` and `catalog.db*`).

Before the demo: alice registers in T3 and logs in in T4, both subscribe to
UDP (F5) and join `#general` (F4), and One Piece is in her library at chapter
1095. bob registers in T5, does not subscribe, and joins room `naruto`.

## Steps

| # | Protocol | Action | Expected |
|---|----------|--------|----------|
| 1 | HTTP + gRPC | T3: F2, search `frieren`, open, `a` → reading; F3, `u` → 10 | details from the catalog; entry saved with a new version |
| 2 | TCP | T3: F3, One Piece, `u` → 1100 | T4 shows 1100 by itself ("Synced over TCP"); T5 unchanged; T3 gets no echo |
| 3 | UDP | T6: release | T3 and T4: "NEW CHAPTER (UDP): One Piece chapter 1161 is out!"; T5 nothing (not subscribed) |
| 4 | WebSocket | T3 and T4 chat in `#general`, T5 in `#naruto`; quit T4 | rooms are isolated; T3 sees "alice left the chat" and keeps chatting |
| 5 | gRPC failure | stop T1; T3 searches `naruto`; start T1; search again | within 3 s: "the catalog service is unavailable, try again shortly (HTTP 503)", status bar red, TUI responsive; then results |
| 6 | Persistence | restart T2 | TUI reconnects TCP in ~2 s; library still 1100 / 10; One Piece total still 1161 |
| 7 | Validation | T3: One Piece, `u` → 1200 | "chapter 1200 is out of range for One Piece, valid range: 0-1161 (HTTP 400)"; value unchanged |

[tests/e2e/tui_test.go](../tests/e2e/tui_test.go) runs steps 1–4 and 7
automatically on a simulated screen.
