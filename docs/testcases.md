# Test cases

Every requirement has a numbered case, so you can compare this list with a
grader's checklist line by line. All of them run automatically.

## How to run

One command runs everything (go vet, every Go test, then the CLI smoke test)
and writes `test-report.txt`:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\run-tests.ps1
```

| Want to run | Command |
|-------------|---------|
| Only the Go tests (no CLI) | `scripts\run-tests.ps1 -SkipCli` |
| One area, e.g. TCP | `scripts\run-tests.ps1 -SkipCli -Run AcceptanceTCP` |
| Some cases | `go test ./tests/e2e -run "TestAcceptanceAuth/TC-AUTH-0[1-5]" -v` |
| Only the CLI checks | `powershell -ExecutionPolicy Bypass -File scripts\cli-smoke-test.ps1` |
| Plain Go | `go test ./...` (about 30 s) |

- **TC-...** cases are grouped by feature under [tests/e2e](../tests/e2e).
  Each test starts the Catalog Service (gRPC) and the backend (HTTP/WebSocket,
  TCP, UDP) on random ports with temporary databases, so they never touch
  `mangahub.db` or `catalog.db` and can run while your own servers are up.
- **CLI-...** checks are in [scripts/cli-smoke-test.ps1](../scripts/cli-smoke-test.ps1).
  It builds `mangahub.exe`, starts `mangahub server start` (catalog and
  backend in one process) on ports 18080, 19090, 19091 and 19092 with
  throwaway databases and the real `data/`
  catalog, and runs the commands from the README. Your `~/.mangahub` profiles
  are not used.
- The protocol flow tests in [tests/e2e](../tests/e2e) and the tests for
  [catalog](../backend/catalog/catalog_test.go), [core](../backend/core/core_test.go), [auth](../backend/auth/auth_test.go),
  [manga](../pkg/catalogseed/seed_test.go), and [utils](../pkg/utils/validate_test.go)
  run as well.

The TC cases use a small catalog of 7 series, one per publication status:
`one-piece` (ongoing, 1100 chapters), `frieren` (ongoing, 0 chapters listed, so only chapter 0 is valid),
`death-note` and `fruits-basket` (completed), `berserk` and `nana`
(hiatus), `dead-tube` (cancelled).

## When the grader's list has a case that is not here

1. Find the closest section below and copy a similar `t.Run(...)` block in the
   matching test file under `tests/e2e`.
2. Give it the next number and run it with
   `go test ./tests/e2e -run "Acceptance/TC-XXX-NN" -v`.
3. If it fails, the test output shows the request and what came back.

## Cases

### Authentication (HTTP)

| ID | Case |
|----|------|
| TC-AUTH-01 | register returns 201, a token and the user |
| TC-AUTH-02 | email is optional |
| TC-AUTH-03 | duplicate username is 409 |
| TC-AUTH-04 | duplicate email is 409 |
| TC-AUTH-05 | invalid usernames are 400 |
| TC-AUTH-06 | weak passwords are 400 |
| TC-AUTH-07 | invalid emails are 400 |
| TC-AUTH-08 | malformed JSON is 400 |
| TC-AUTH-09 | login with username returns a working token |
| TC-AUTH-10 | login with email works |
| TC-AUTH-11 | wrong password is 401 |
| TC-AUTH-12 | unknown account is 401, the same answer as a wrong password |
| TC-AUTH-13 | missing login fields are 400 |
| TC-AUTH-14 | GET /auth/me returns the token's user |
| TC-AUTH-15 | bad tokens are 401 |
| TC-AUTH-16 | responses never contain the password or its hash |
| TC-AUTH-17 | admin account exists with the admin role |
| TC-AUTH-18 | token from HTTP is accepted by TCP, UDP and WebSocket |

### Manga catalog (HTTP)

| ID | Case |
|----|------|
| TC-MANGA-01 | list returns every manga sorted by title |
| TC-MANGA-02 | search by title is case-insensitive and partial |
| TC-MANGA-03 | search by author |
| TC-MANGA-04 | search by id |
| TC-MANGA-05 | filter by genre (case-insensitive) |
| TC-MANGA-06 | filter by status |
| TC-MANGA-07 | query, genre and status combine |
| TC-MANGA-08 | no match returns 200 with an empty list |
| TC-MANGA-09 | pagination with limit and offset |
| TC-MANGA-10 | invalid search parameters are 400 |
| TC-MANGA-11 | SQL injection and LIKE wildcards are treated as text |
| TC-MANGA-12 | non-ASCII search works |
| TC-MANGA-13 | details have every field |
| TC-MANGA-14 | unknown manga is 404 |
| TC-MANGA-15 | details include my progress when logged in |
| TC-MANGA-16 | an invalid token on a public endpoint is ignored |

### Library and reading progress (HTTP)

| ID | Case |
|----|------|
| TC-LIB-01 | add with defaults: plan_to_read, chapter 0 |
| TC-LIB-02 | add with status, chapter and rating |
| TC-LIB-03 | status spellings are normalized |
| TC-LIB-04 | adding a finished series as completed sets the last chapter |
| TC-LIB-05 | adding the same manga twice is 409 |
| TC-LIB-06 | adding an unknown manga is 404 |
| TC-LIB-07 | invalid add requests are 400 |
| TC-LIB-08 | a manga listing 0 chapters accepts only chapter 0 |
| TC-LIB-09 | list returns every entry with a total |
| TC-LIB-10 | list filtered by status |
| TC-LIB-11 | progress update on a planned manga moves it to reading |
| TC-LIB-12 | reaching the last chapter of a finished series completes it |
| TC-LIB-13 | updating only the rating keeps chapter and status |
| TC-LIB-14 | updating only the status keeps chapter and rating |
| TC-LIB-15 | invalid updates are 400 and change nothing |
| TC-LIB-16 | updating a manga that is not in the library is 404 |
| TC-LIB-17 | remove is 204, removing again is 404 |
| TC-LIB-18 | a removed manga can be added again |
| TC-LIB-19 | users only see and change their own library |
| TC-LIB-20 | library endpoints need a token |

### Chapter release (admin)

| ID | Case |
|----|------|
| TC-ADMIN-01 | a normal user cannot release chapters (403) |
| TC-ADMIN-02 | release without a token is 401 |
| TC-ADMIN-03 | releasing an unknown manga is 404 |
| TC-ADMIN-04 | completed and cancelled series get no chapters (422) |
| TC-ADMIN-05 | release adds one chapter and is stored |
| TC-ADMIN-06 | a released chapter can be read |

### TCP progress sync

| ID | Case |
|----|------|
| TC-TCP-01 | ping is answered before authentication |
| TC-TCP-02 | welcome has session, user and device |
| TC-TCP-03 | sessions get different ids |
| TC-TCP-04 | a first message that is not auth closes the connection |
| TC-TCP-05 | invalid, expired and service tokens are refused |
| TC-TCP-06 | bad messages after auth get an error but keep the connection |
| TC-TCP-07 | status reports the session |
| TC-TCP-08 | a progress update reaches the user's other sessions only |
| TC-TCP-09 | progress with a status |
| TC-TCP-10 | invalid progress is rejected and not stored |
| TC-TCP-11 | updates from both HTTP routes reach TCP sessions |
| TC-TCP-12 | device count follows connects and disconnects |
| TC-TCP-13 | the nine other sessions of one user receive the update |
| TC-TCP-14 | concurrent users only receive their own updates |
| TC-TCP-15 | an oversized line drops only that client |
| TC-TCP-16 | abrupt disconnects do not break the server |

### UDP chapter notifications

| ID | Case |
|----|------|
| TC-UDP-01 | ping is answered without registration |
| TC-UDP-02 | a subscription with a bad token is refused |
| TC-UDP-03 | invalid JSON and unknown types get an error |
| TC-UDP-04 | test before subscribing asks to subscribe |
| TC-UDP-05 | a subscription (old name: register) confirms the user and the scope |
| TC-UDP-06 | test notification round trip |
| TC-UDP-07 | release notification has every field |
| TC-UDP-08 | every follower receives the release |
| TC-UDP-09 | non-followers get nothing, all=true gets everything |
| TC-UDP-10 | an unacknowledged notification is sent 3 times with the same id |
| TC-UDP-11 | a client that never acks is dropped after 3 notifications |
| TC-UDP-12 | unregister stops notifications |
| TC-UDP-13 | removing the manga from the library stops its notifications |
| TC-UDP-14 | an ack for an unknown id is ignored |

### WebSocket chat

| ID | Case |
|----|------|
| TC-WS-01 | a plain GET is not upgraded (400) |
| TC-WS-02 | a first frame that is not join is refused |
| TC-WS-03 | join with a bad token is refused |
| TC-WS-04 | join an unknown room is refused |
| TC-WS-05 | default room is general; manga rooms are case-insensitive |
| TC-WS-06 | everyone in the room receives a message, sender included |
| TC-WS-07 | rooms are isolated |
| TC-WS-08 | joins and leaves are announced |
| TC-WS-09 | switch moves to another room |
| TC-WS-10 | users lists everyone online in every room |
| TC-WS-11 | private messages reach only the recipient and the sender |
| TC-WS-12 | pm errors: offline user, missing recipient |
| TC-WS-13 | message length: 500 characters ok, 501 refused, empty ignored |
| TC-WS-14 | unknown message types get an error |
| TC-WS-15 | HTML is relayed as text, not interpreted by the server |
| TC-WS-16 | history keeps the last 50 messages of a room |
| TC-WS-17 | GET /chat/history over HTTP |
| TC-WS-18 | a chapter release is announced in the manga room and in general |

### gRPC services

| ID | Case |
|----|------|
| TC-GRPC-01 | health check reports SERVING |
| TC-GRPC-02 | GetManga and SearchManga answer the backend |
| TC-GRPC-03 | status codes: NotFound, InvalidArgument |
| TC-GRPC-04 | UpdateChapters needs a service token |
| TC-GRPC-05 | an HTTP search is served by the catalog process |
| TC-GRPC-06 | the admin release goes through UpdateChapters |
| TC-GRPC-07 | a stopped catalog gives a bounded 503, a restarted one serves again |

### HTTP server behaviour

| ID | Case |
|----|------|
| TC-HTTP-01 | health reports ok |
| TC-HTTP-02 | responses are JSON |
| TC-HTTP-03 | CORS headers and preflight |
| TC-HTTP-04 | unknown routes are 404 with a JSON error |
| TC-HTTP-05 | web UI is served |
| TC-HTTP-06 | request bodies over 64 KB are refused |
| TC-HTTP-07 | health counts chat users |

### Concurrency

| ID | Case |
|----|------|
| TC-CONC-01 | 20 users register at the same time |
| TC-CONC-02 | the same username registered 10 times at once succeeds once |
| TC-CONC-03 | 50 parallel progress updates all succeed |
| TC-CONC-04 | 100 parallel searches |
| TC-CONC-05 | a message reaches 20 chat users |

### Failure handling: shutdown, catalog down, restart

| ID | Case |
|----|------|
| TC-FAIL-01 | TCP clients receive bye before the server closes |
| TC-FAIL-02 | chat clients receive a close frame |
| TC-FAIL-03 | ports are released after shutdown |
| TC-FAIL-04 | health reports the catalog as unavailable (503) |
| TC-FAIL-05 | manga requests get 503 with a clear message, not a hang |
| TC-FAIL-06 | login and the library list still work without the catalog |
| TC-FAIL-07 | accounts survive a restart |
| TC-FAIL-08 | library, progress and version survive a restart |
| TC-FAIL-09 | released chapters are not reset by the seed files |
| TC-FAIL-10 | the admin account is not duplicated or reset |

### TUI and web notifications

| ID | Case |
|----|------|
| TestAcceptanceTUI | two tview TUIs of one user on a simulated screen: a wrong password shows the 401, login, search, open, add, an out-of-range chapter is refused, a saved chapter appears in the other TUI over TCP (version 2), UDP subscribe and a new-chapter notice after an admin release, WebSocket chat between the two, logout |
| TestAcceptanceWebNotify | the web app's `/ws/notify` gets a release notice for a title in the user's library |

### CLI smoke test (scripts/cli-smoke-test.ps1)

| ID | Command checked | Expected |
|----|-----------------|----------|
| CLI-01 | version | succeeds, prints `mangahub 1\.` |
| CLI-02 | server status: all services up | succeeds, prints `all services reachable` |
| CLI-03 | help lists the commands | succeeds, prints `library` |
| CLI-04 | register alice | succeeds, prints `Account created` |
| CLI-05 | register alice again fails | fails, message has `already` |
| CLI-06 | register with a bad username fails | fails, message has `username` |
| CLI-07 | register with a weak password fails | fails, message has `password` |
| CLI-08 | login with a wrong password fails | fails with an error |
| CLI-09 | login alice | succeeds |
| CLI-10 | auth status shows the user | succeeds, prints `alice` |
| CLI-11 | commands need a login | fails, message has `not logged in` |
| CLI-12 | manga search "one piece" | succeeds, prints `One Piece` |
| CLI-13 | manga search with no result | succeeds, prints `No manga found` |
| CLI-14 | manga list --genre shounen | succeeds, prints `Found` |
| CLI-15 | manga info one-piece | succeeds, prints `ONE PIECE` |
| CLI-16 | manga info of an unknown id fails | fails, message has `not found` |
| CLI-17 | library add one-piece | succeeds, prints `Added One Piece` |
| CLI-18 | library add twice fails | fails, message has `already` |
| CLI-19 | library add unknown manga fails | fails, message has `not found` |
| CLI-20 | library add a completed series | succeeds, prints `Added Death Note` |
| CLI-21 | library list | succeeds, prints `One Piece` |
| CLI-22 | progress update | succeeds, prints `Progress updated` |
| CLI-23 | progress update out of range fails | fails, message has `out of range` |
| CLI-24 | progress going backwards needs --force | fails, message has `behind` |
| CLI-25 | progress backwards with --force | succeeds, prints `Progress updated` |
| CLI-26 | library update rating | succeeds, prints `Updated One Piece` |
| CLI-27 | manga info shows my progress | succeeds, prints `Your status` |
| CLI-28 | sync push over TCP | succeeds, prints `saved over TCP` |
| CLI-29 | sync push out of range fails | fails, message has `out of range` |
| CLI-30 | sync status | succeeds |
| CLI-31 | notify test round trip | succeeds, prints `Received` |
| CLI-32 | chat send | succeeds, prints `Sent to` |
| CLI-33 | chat history has the message | succeeds, prints `hello from the CLI test` |
| CLI-34 | chat send to a manga room | succeeds, prints `Sent to` |
| CLI-35 | chat send to an unknown room fails | fails with an error |
| CLI-36 | grpc manga get | succeeds, prints `GetManga via gRPC` |
| CLI-37 | grpc manga search | succeeds, prints `SearchManga via gRPC` |
| CLI-38 | grpc manga get unknown id fails | fails with an error |
| CLI-41 | a normal user cannot release | fails with an error |
| CLI-42 | admin login | succeeds |
| CLI-43 | admin release one-piece | succeeds, prints `Released One Piece` |
| CLI-44 | admin release a completed series fails | fails, message has `completed` |
| CLI-45 | library remove | succeeds, prints `Removed` |
| CLI-46 | library remove again fails | fails with an error |
| CLI-47 | auth logout | succeeds |
| CLI-48 | after logout commands need a login | fails, message has `not logged in` |
| CLI-49 | server status with servers down fails | fails, message has `no service reachable` |
| CLI-50 | manga search with servers down fails clearly | fails, message has `cannot reach` |
