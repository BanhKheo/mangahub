# API reference

## REST API (http://localhost:8080)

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
| 503 | the gRPC core is unreachable |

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

**POST /manga/:id/release** 🔒 admin — adds one chapter, notifies followers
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
 "current_chapter": 1095, "total_chapters": 1160, "rating": 9, "updated_at": 1790873600}
```

Statuses: `reading`, `completed`, `plan_to_read`, `on_hold`, `dropped`
(`plan-to-read` is accepted too). Rating: 1–10, 0 = none.

**GET /users/library?status=** 🔒 → `{"items": [entry, ...], "total": 3}`, newest first.

**POST /users/library** 🔒 — `{"manga_id": "one-piece", "status": "reading", "current_chapter": 0, "rating": 0}` → `201` entry.
Only `manga_id` is required; status defaults to `plan_to_read`. Adding a
finished series as `completed` sets the chapter to the last one.

**PUT /users/progress** 🔒 — `{"manga_id": "one-piece", "current_chapter": 1096}` → `200` entry.
Send any of `current_chapter`, `status`, `rating`; the others keep their
value. The update is broadcast to the user's TCP-connected devices. Optional
header `X-Mangahub-Client: <name>` labels the source (`http:<name>`).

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

**GET /ws/chat** — WebSocket upgrade, see [protocols.md](protocols.md#websocket-chat).

**GET /ws/notify** — WebSocket for release notices. Send
`{"type": "auth", "token": "..."}` first; the server answers `{"type": "ready"}`.
Then, when a title in your library gets a chapter:
`{"type": "release", "manga_id": "one-piece", "manga_title": "One Piece", "chapter": 1161, "timestamp": 1790960000}`.
A bad token gets `{"type": "error", "message": "..."}`, then a close with code 1008.

**GET /chat/history?room=general** 🔒 → `{"room": "general", "messages": [...]}` (last 50, kept in memory).

**GET /health** → `200 {"status": "ok", "http": "ok", "core": "ok", "chat_users": 2, "time": ...}`,
or `503` with `"status": "degraded", "core": "unavailable"`.

**GET /ui/** — the web UI. Files carry an `ETag`, and `If-None-Match`
gets `304`. Fonts and icon files (not `icons/icons.js`) are cached for a day; HTML, CSS and JS use
`Cache-Control: no-cache`, so the browser checks the ETag each time.
The UI is served with a strict `Content-Security-Policy` (only `'self'`, no
inline scripts or style attributes, no framing). Every response also has
`X-Content-Type-Options: nosniff`, `Referrer-Policy:
strict-origin-when-cross-origin` and `X-Frame-Options: DENY`.

### curl example

```sh
TOKEN=$(curl -s localhost:8080/auth/login -d '{"username":"alice","password":"secret123"}' | jq -r .token)
curl -s localhost:8080/users/library -H "Authorization: Bearer $TOKEN"
curl -s -X PUT localhost:8080/users/progress -H "Authorization: Bearer $TOKEN" \
     -d '{"manga_id":"one-piece","current_chapter":1096}'
```

## gRPC services (localhost:50051)

The schemas are grouped by feature under [proto/](../proto). Send the token as
metadata `authorization: Bearer <token>`. Public methods: `Register`, `Login`,
`SearchManga`, `GetManga`, `RelatedManga` and the health service.

| Service | Method | Notes |
|---------|--------|-------|
| [AuthService](../proto/auth.proto) | `Register(RegisterRequest) → AuthResponse` | |
| | `Login(LoginRequest) → AuthResponse` | username or email |
| | `Refresh(RefreshRequest) → AuthResponse` | new token for the caller |
| [MangaService](../proto/manga.proto) | `SearchManga(SearchMangaRequest) → SearchMangaResponse` | query, genre(s), status, starts_with, sort, limit, offset |
| | `GetManga(GetMangaRequest) → Manga` | |
| | `RelatedManga(RelatedMangaRequest) → SearchMangaResponse` | shared genres; a token hides your library |
| | `ReleaseChapter(ReleaseChapterRequest) → Manga` | admin |
| [LibraryService](../proto/library.proto) | `GetLibrary`, `AddToLibrary`, `UpdateProgress`, `RemoveFromLibrary` | caller's own library |
| | `GetHistory`, `RecordHistory`, `ClearHistory` | caller's reading history, last 50 |
| [EventService](../proto/events.proto) | `Subscribe(SubscribeRequest) → stream Event` | server-side streaming; `service` or `admin` role; `after_seq` replays missed events |
| grpc.health.v1.Health | `Check` | |

Status codes follow the REST table: `InvalidArgument`, `Unauthenticated`,
`PermissionDenied`, `NotFound`, `AlreadyExists`, `FailedPrecondition`,
`Internal`. Reflection is enabled, so [grpcurl](https://github.com/fullstorydev/grpcurl) works:

```sh
grpcurl -plaintext localhost:50051 list
grpcurl -plaintext -d '{"id":"one-piece"}' localhost:50051 mangahub.v1.MangaService/GetManga
grpcurl -plaintext -H "authorization: Bearer $TOKEN" \
        -d '{"manga_id":"one-piece","current_chapter":1097,"source":"grpcurl"}' \
        localhost:50051 mangahub.v1.LibraryService/UpdateProgress
```

Or with the CLI: `mangahub grpc manga get --id one-piece`.

### Regenerating the Go contract

Edit the feature's `.proto` file. Each file contains the RPCs and messages
for one service. [mangahub.proto](../proto/mangahub.proto) re-exports the
contract for consumers that import it as a whole. All files share the
`mangahub.v1` Protobuf package and the `mangahub/gen/mangahubpb` Go import path.

With `protoc`, `protoc-gen-go` and `protoc-gen-go-grpc` on PATH, run
`make proto` at the repository root. The equivalent in PowerShell is

```powershell
$protoFiles = Get-ChildItem -LiteralPath proto -Filter '*.proto' -File | ForEach-Object { "proto/$($_.Name)" }
protoc -I proto --go_out=gen --go_opt=module=mangahub/gen --go-grpc_out=gen --go-grpc_opt=module=mangahub/gen @protoFiles
```

Commit the schema changes and the resulting files in [gen/mangahubpb](../gen/mangahubpb) together.
HTTP JSON fields are defined in the feature DTOs for [auth](../backend/httpserver/auth/dto.go), [manga](../backend/httpserver/manga/dto.go) and [library](../backend/httpserver/library/dto.go).
