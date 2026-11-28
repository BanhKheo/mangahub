# Demo script

About 10 minutes. Shows the five protocols working together, then failure
handling. Build first: `go build -o bin/ ./cmd/...` (on Windows the programs
are `bin\mangahub.exe` etc.; below, `mangahub` means `bin/mangahub`).

Use a fresh database for a clean demo: delete `mangahub.db*` before starting.

## Terminals

| # | Role | Command |
|---|------|---------|
| 1 | servers | `mangahub server start` (or the four `cmd/*-server` programs) |
| 2 | alice's laptop (TCP) | `mangahub sync connect` |
| 3 | alice's phone (TCP) | `mangahub -p phone sync connect` |
| 4 | alice's notifications (UDP) | `mangahub notify subscribe` |
| 5 | commands | everything else |
| browser | bob | http://localhost:8080/ui/ |

## 1. Health and HTTP (terminal 5)

```sh
mangahub server status                       # five services online, with timings
mangahub auth register --username alice --email alice@example.com
mangahub manga search "one piece"
mangahub manga list --genre josei --limit 5
mangahub manga info frieren
mangahub library add --manga-id one-piece --status reading --chapter 1095
mangahub library add --manga-id death-note --status completed --rating 9
mangahub library list
```

Point out: JWT saved in the profile, validation errors
(`mangahub auth register --username x --password abc`), 409 when adding twice.

## 2. TCP sync across devices

Set up the phone profile once: `mangahub -p phone auth login --username alice`
and `mangahub -p phone config set device phone`. Then start terminals 2 and 3
(`devices: 2` appears in the second welcome).

```sh
mangahub progress update --manga-id one-piece --chapter 1100       # HTTP
mangahub -p phone sync push --manga-id one-piece --chapter 1101    # TCP
mangahub grpc progress update --manga-id one-piece --chapter 1102  # gRPC
```

Each update appears in terminals 2 and 3 within milliseconds, labelled with
its source (`cli (HTTP)`, `device 'phone'`, `cli (gRPC)`). Explain the path:
every write goes to the gRPC core, which publishes an event; the TCP server
follows the event stream and pushes to every connection of that user.

Also show validation: `--chapter 99999` (out of range) and `--chapter 10`
(behind current progress, needs `--force`).

## 3. gRPC directly

```sh
mangahub grpc manga get --id one-piece
mangahub grpc manga search --query urasawa
grpcurl -plaintext localhost:50051 list        # if grpcurl is installed
```

## 4. WebSocket chat

Browser: register `bob`, open Chat. Terminal 5:

```sh
mangahub chat join --manga-id one-piece
```

Inside the chat: type a message, `/users`, `/general`, `/pm bob hi`,
`/manga one-piece`, `/quit`. In the browser, open One Piece → "Discuss in
chat" to join the same room. Messages appear on both sides instantly; HTML
typed in the browser shows as text.

## 5. UDP chapter release (admin)

```sh
mangahub -p admin auth login --username admin --password admin123
mangahub -p admin admin release --manga-id one-piece
```

Terminal 4 prints `NEW: One Piece chapter 1161 is out!` (the CLI acks it).
The chat rooms `#one-piece` and `#general` get an announcement. Releasing
`death-note` fails: completed series get no chapters. `mangahub notify test`
shows a round trip.

## 6. Failure handling

- Stop the servers with Ctrl+C in terminal 1: the TCP monitors print
  "server is shutting down" and start reconnecting; start the servers again
  and they reconnect by themselves. Data is still there (`library list`).
- Run the servers separately and stop only `grpc-server`:
  `mangahub server status` shows the core offline and HTTP `degraded`;
  `manga search` returns a clear 503; restarting the core restores everything
  and the event streams resubscribe (see the core's log).
- Run `go test ./...` to show the unit, integration and end-to-end tests.
