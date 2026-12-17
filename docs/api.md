# API reference

## REST API (http://localhost:8080)

The spec's routes live under `/api`; the TUI uses only those:

| Method and path | What |
|-----------------|------|
| `POST /api/auth/register`, `POST /api/auth/login`, `GET /api/auth/me` 🔒, `POST /api/auth/refresh` 🔒 | accounts |
| `GET /api/manga?q=...`, `GET /api/manga/:id`, `GET /api/manga/:id/related` | catalog, through gRPC |
| `GET /api/library` 🔒, `POST /api/library` 🔒 | list, add |
| `PUT /api/library/:manga_id/progress` 🔒 | chapter, status, rating |
| `DELETE /api/library/:manga_id` 🔒 | remove |
| `POST /api/admin/manga/:id/release` 🔒 admin | one more chapter (gRPC `UpdateChapters`), UDP notice |
| `GET /api/health` | backend and catalog state |
| `GET /ws` | WebSocket chat |

The same handlers are also mounted at the older paths the web UI and the CLI
use (`/auth/...`, `/manga/...`, `/users/library`, `/users/progress`,
`/users/history`, `/ws/chat`, `/ws/notify`, `/health`). The sections below
give the older path where the body is described; the `/api` route takes the
same body (the progress route takes the manga id from the path).

JSON in, JSON out. Protected endpoints need `Authorization: Bearer <token>`.
Errors always look like `{"error": "message"}`. CORS is open to any origin.

| Status | When |
|--------|------|
| 400 | invalid JSON or invalid input (bad chapter, status, password, ...) |
| 401 | missing, invalid or expired token; wrong password |
| 403 | not allowed (releasing a chapter without the admin role) |
| 404 | unknown manga, manga not in your library, unknown account |
| 409 | username/email taken, manga already in your library |
| 422 | releasing a chapter of a completed series |
| 503 | the Catalog Service did not answer within its deadline (3 s): `{"error": "the catalog service is unavailable, try again shortly"}` |

### Accounts

**POST /auth/register** — `{"username": "alice", "email": "alice@example.com", "password": "secret123"}` → `201`

```json
{"token": "eyJ...", "expires_at": 1790960000,
 "user": {"id": 2, "username": "alice", "email": "alice@example.com", "role": "user", "created_at": 1790873600}}
```

Email is optional. Username: 3–30 letters, digits or `_`. Password: 8–72
characters with at least one letter and one digit.

**POST /auth/login** — `{"username": "alice", "password": "secret123"}` (the
username may be an email) → `200`, same body as register.

**GET /auth/me** 🔒 → `{"user": {"id": 2, "username": "alice", "role": "user"}, "expires_at": 1790960000}`

**POST /auth/refresh** 🔒 → `200`, same body as login: a new token for the
same user, with a fresh expiry. The old token stays valid until it expires.

### Manga

**GET /manga?q=&genre=&status=&starts_with=&sort=&limit=20&offset=0** — search
title, author or id; filter by genre (`Shounen`, `Romance`, ...) and status
(`ongoing`, `completed`, `hiatus`, `cancelled`). `limit` ≤ 100.

- `genre` may be repeated or comma separated (`genre=Action,Fantasy`); a
  title must have every genre given (AND), at most 5.
- `starts_with` is one letter `a`–`z`, or `#` for titles that start with
  anything else.
- `sort` is `title` (the default), `chapters` (most first), `updated` (last
  release first) or `added` (newest first).
- With a token, each item carries `my_entry` when it is in your library.

Each manga has `added_at` and `updated_at` (Unix seconds). `updated_at`
moves on each release.

```json
{"items": [{"id": "one-piece", "title": "One Piece", "author": "Oda Eiichiro",
            "genres": ["Action", "Adventure", "Comedy", "Fantasy", "Shounen"],
            "status": "ongoing", "total_chapters": 1160,
            "description": "Monkey D. Luffy sets out to sea ..."}],
 "total": 1, "limit": 20, "offset": 0}
```

**GET /manga/:id** — one manga. With a token, `my_entry` holds your library
entry for it (absent if it is not in your library).

**GET /manga/:id/related?limit=6&offset=0** — titles that share genres with
this one, most shared first, then most chapters. With a token, titles in
your library are left out. Same body as `GET /manga`.

**POST /api/admin/manga/:id/release** (also `POST /manga/:id/release`) 🔒 admin — calls the
catalog's `UpdateChapters` with total + 1, notifies followers
over UDP and on `/ws/notify`, and announces it in the chat. Returns the
updated manga.

### Reader (covers and chapters from MangaDex)

Browsers cannot load MangaDex images directly (MangaDex answers cross-site
image requests with an anti-bot challenge), so the API server fetches them and
serves them here. The cover, chapter list and page image routes are public
(`<img>` tags cannot send a token, and guests may see what a manga has);
`GET /reader/chapters/:chapter`, which hands out a chapter's pages, needs a
JWT, so guests must log in to read. They never take a URL from the client: covers are looked up by MangaHub
manga id and pages by MangaDex chapter id, so they cannot be used as an open
proxy. Calls to `api.mangadex.org` are kept under 5 per second, and images are
cached in memory (96 MB). Titles are matched to MangaDex by the catalogue's
MangaDex cover URL, or else by a title search done once per title.

**GET /reader/manga/:id/cover** → a 256px JPEG cover, or `404` if MangaDex has
no match (the web UI then draws a placeholder).

**GET /reader/manga/:id/chapters?lang=en&offset=0** — chapters in reading
order, 100 per page. `lang` is `en` or `vi`. Pornographic chapters are left
out. Officially licensed chapters have `pages: 0` and an `external_url` to
the publisher's site. MangaDex often has several uploads of one chapter
number (two groups, or a fan and an official release); all are listed.
`original_language` (for example `ja`, `ko`, `zh`) is the title's language
on MangaDex; the web reader uses it to pick the reading direction.
`languages` lists the MangaDex codes the title has chapters in (`null` if
MangaDex could not say). MangaDex counts chapters it has taken down, so
`en` and `vi` are checked against their first page of chapters and left
out when it is empty; other codes are passed on as MangaDex lists them.

```json
{"mangadex_id": "a77742b1-befd-49a4-bff5-1ad4e6b0ef7b",
 "chapters": {"items": [{"id": "73af4d8d-...", "chapter": "1", "volume": "1",
                         "title": "A Dog and a Chainsaw", "pages": 53, "group": "Mangastream"}],
              "total": 108, "limit": 100, "offset": 0},
 "original_language": "ja",
 "languages": ["en", "vi", "es-la", "pt-br", "fr"]}
```

**GET /reader/chapters/:chapter** → the page URLs of one chapter:
`{"id": "...", "pages": ["/reader/chapters/<id>/pages/0", ...], "mangadex_url": "https://mangadex.org/chapter/<id>"}`

**GET /reader/chapters/:chapter/pages/:n** → page `n` (from 0) as an image,
the compressed "data-saver" version.

Errors: `400` bad id or `lang`, `401` no token (chapter pages), `404` not on MangaDex, `502` MangaDex did not
answer. Chapters on MangaDex are mostly fan translations: the web UI credits
the scanlation group and MangaDex on every chapter, and the feature is meant
for a local demo, not a public site.

### Library

An entry looks like:

```json
{"manga_id": "one-piece", "manga_title": "One Piece", "status": "reading",
 "current_chapter": 1095, "total_chapters": 1160, "rating": 9, "version": 3, "updated_at": 1790873600}
```

`version` starts at 1 and grows by one with every saved change; clients
apply a pushed change only if its version is newer than the one they show.
`current_chapter` must be within `0..total_chapters` of the catalog.

Statuses: `reading`, `completed`, `plan_to_read`, `on_hold`, `dropped`
(`plan-to-read` is accepted too). Rating: 1–10, 0 = none.

**GET /users/library?status=** 🔒 → `{"items": [entry, ...], "total": 3}`, newest first.

**POST /users/library** 🔒 — `{"manga_id": "one-piece", "status": "reading", "current_chapter": 0, "rating": 0}` → `201` entry.
Only `manga_id` is required; status defaults to `plan_to_read`. Adding a
finished series as `completed` sets the chapter to the last one.

**PUT /users/progress** 🔒 — `{"manga_id": "one-piece", "current_chapter": 1096}` → `200` entry.
Send any of `current_chapter`, `status`, `rating`; the others keep their
value. After the database write the change is pushed over TCP to the user's
other sessions. Optional headers: `X-Mangahub-Client: <name>` labels the
source (`http:<name>`); `X-Mangahub-Session: <tcp session id>` names the
caller's own TCP session, which is not sent its own change. The same applies
to `POST /users/library`.

**DELETE /users/library/:manga_id** 🔒 → `204`

**GET /users/history?limit=50** 🔒 → `{"items": [...]}`, the chapters you
opened, newest first. The server keeps the last 50.

```json
{"items": [{"manga_id": "berserk", "manga_title": "Berserk", "cover_url": "...",
            "chapter_id": "73af4d8d-...", "chapter": "3", "read_at": 1790960000}]}
```

**POST /users/history** 🔒 — `{"manga_id": "berserk", "chapter_id": "73af4d8d-...", "chapter": "3"}`
→ `201` entry. Opening a chapter again moves it to the top.

**DELETE /users/history** 🔒 → `204`

### Chat and health

**GET /ws** (also `/ws/chat`) — WebSocket upgrade, see [protocols.md](protocols.md#websocket-chat).

**GET /ws/notify** — WebSocket for release notices. Send
`{"type": "auth", "token": "..."}` first; the server answers `{"type": "ready"}`.
Then, when a title in your library gets a chapter:
`{"type": "release", "manga_id": "one-piece", "manga_title": "One Piece", "chapter": 1161, "timestamp": 1790960000}`.
A bad token gets `{"type": "error", "message": "..."}`, then a close with code 1008.

**GET /chat/history?room=general** 🔒 → `{"room": "general", "messages": [...]}` (last 50, kept in memory).

**GET /api/health** (also `/health`) → `200 {"status": "ok", "backend": "ok", "catalog": "ok", "chat_users": 2, "time": ...}`,
or `503` with `"status": "degraded", "catalog": "unavailable"`.

**GET /ui/** — the web UI. Files carry an `ETag`, and `If-None-Match`
gets `304`. Fonts and icon files (not `icons/icons.js`) are cached for a day; HTML, CSS and JS use
`Cache-Control: no-cache`, so the browser checks the ETag each time.
The UI is served with a strict `Content-Security-Policy` (only `'self'`, no
inline scripts or style attributes, no framing). Every response also has
`X-Content-Type-Options: nosniff`, `Referrer-Policy:
strict-origin-when-cross-origin` and `X-Frame-Options: DENY`.

### curl example

```sh
TOKEN=$(curl -s localhost:8080/api/auth/login -d '{"username":"alice","password":"alice2026"}' | jq -r .token)
curl -s localhost:8080/api/library -H "Authorization: Bearer $TOKEN"
curl -s -X PUT localhost:8080/api/library/one-piece/progress -H "Authorization: Bearer $TOKEN" \
     -d '{"current_chapter":1096}'
```

## gRPC: Catalog Service (localhost:9092)

The Catalog Service is the only gRPC server. The backend calls it with a
deadline (`MANGAHUB_CATALOG_TIMEOUT`, 3 s). Reads are public;
`UpdateChapters` needs metadata `authorization: Bearer <token>` with the
`service` or `admin` role (the backend signs a short-lived service token).

| Method | Notes |
|--------|-------|
| `SearchManga(SearchMangaRequest) → SearchMangaResponse` | query, genre(s), status, starts_with, sort, limit ≤ 100, offset |
| `GetManga(GetMangaRequest) → Manga` | `NotFound` for an unknown id |
| `RelatedManga(RelatedMangaRequest) → SearchMangaResponse` | shared genres; `exclude_ids` leaves titles out |
| `UpdateChapters(UpdateChaptersRequest{manga_id, total_chapters}) → Manga` | `FailedPrecondition` for a completed series, `InvalidArgument` if the total goes down |
| `grpc.health.v1.Health/Check` | |

MangaService is the only gRPC service, and [proto/manga.proto](../proto/manga.proto)
is the only `.proto` file. Accounts, libraries, history and events never
leave the backend process, so they are plain Go types
([backend/core/types.go](../backend/core/types.go)) and the HTTP, TCP and UDP
parts call the core's methods directly.

Only `UpdateChapters` needs a token. The backend sends its own service token
for it (`role: service`); it never forwards a user's token to the catalog.

Reflection is enabled, so [grpcurl](https://github.com/fullstorydev/grpcurl) works:

```sh
grpcurl -plaintext localhost:9092 list
grpcurl -plaintext -d '{"id":"one-piece"}' localhost:9092 mangahub.v1.MangaService/GetManga
```

Or with the CLI: `mangahub grpc manga get --id one-piece`.

### Regenerating the Go contract

Edit [proto/manga.proto](../proto/manga.proto). It uses the `mangahub.v1`
Protobuf package and the `mangahub/gen/mangahubpb` Go import path. Only add
new fields with new numbers; do not renumber or retype existing ones.

With `protoc`, `protoc-gen-go` and `protoc-gen-go-grpc` on PATH, run
`make proto` at the repository root. The equivalent in PowerShell is

```powershell
$protoFiles = Get-ChildItem -LiteralPath proto -Filter '*.proto' -File | ForEach-Object { "proto/$($_.Name)" }
protoc -I proto --go_out=gen --go_opt=module=mangahub/gen --go-grpc_out=gen --go-grpc_opt=module=mangahub/gen @protoFiles
```

Commit the schema changes and the resulting files in [gen/mangahubpb](../gen/mangahubpb) together.
HTTP JSON fields are defined in the feature DTOs for [auth](../backend/httpserver/auth/dto.go), [manga](../backend/httpserver/manga/dto.go) and [library](../backend/httpserver/library/dto.go).
