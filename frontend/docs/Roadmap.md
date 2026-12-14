# Roadmap

The ordered backlog for the web UI. Each phase can ship on its own, and the
app works after each one. IDs point to the detailed docs:

| Prefix | Detailed in |
|--------|-------------|
| `S-` | [UI-Style.md](UI-Style.md) |
| `C-` | [UI-Components.md](UI-Components.md) |
| `P-` | [UI-Pages.md](UI-Pages.md) |
| `F-` | [UX-Flows.md](UX-Flows.md) |
| `R-` | [Reader.md](Reader.md) |
| `A-` | [Frontend-Architecture.md](Frontend-Architecture.md) |

Size: **S** ≈ under half a day, **M** ≈ 1 day, **L** ≈ 2–3 days.

## Done (phase 0, branch `feat/frontend-enhance`)

- Dark catalogue theme, header search, ongoing shelf, cover grid with
  badges.
- Guests browse freely; a login gate with the pending action continuing
  after login.
- Two-panel sign-in dialog with a cover wall.
- Full manga page: chips, actions, description, chapter list (language,
  find, sort), Recommended.
- MangaDex reader through the server proxy, with credits.

## Phase 1: foundations (do first; everything else builds on it)

| ID | Item | Size | Done when |
|----|------|------|-----------|
| A-1, F-4 | Hash router with routes for every existing page | M | Refresh keeps the page; Back/Forward work; a manga URL can be shared |
| C-9 | Cards and rows are links | S | Middle-click opens a new tab |
| S-1, S-2 | Name all colours; status colour scale | S | No hex values outside `:root`; all 4 statuses coloured |
| S-5, S-8, S-9 | Type, spacing and breakpoint tokens | M | 4 breakpoints only; no loose font sizes |
| S-12 | `icons.js` | S | No SVG path strings outside it |
| C-5 | Footer with the MangaDex credit | S | Credit visible on every page |
| A-3 | Split CSS into 4 files | S | Same look, 4 files |

## Phase 2: feedback and polish

| ID | Item | Size | Done when |
|----|------|------|-----------|
| C-25, F-6 | Skeletons for every first load | M | No "Loading…" text left |
| C-26, F-7 | Empty/error states with an action | S | Every error has Try again |
| C-15 | Busy buttons | S | Double-clicking Save sends one request |
| C-22–C-24 | Toast roles, Undo action, pause on hover | S | Errors are announced as alerts |
| C-27, C-16 | Confirm dialog; danger button | S | Remove from library asks first |
| C-17, C-18, C-28–C-30 | Auth fields: inline errors, show password, rule ticks, remember user | M | "Username taken" shows under the field |
| F-2 | Re-login on expiry and retry | S | An expired token does not lose the page |

## Phase 3: discovery

| ID | Item | Size | Done when |
|----|------|------|-----------|
| P-1 | Home: spotlight, Continue reading, Ongoing, genres | L | Home is the start route; Browse is a separate route |
| C-1 | User menu | S | Name + Log out replaced by an avatar menu |
| C-2, C-14 | Genre menu; genre chips as links | S | One click from any chip to filtered Browse |
| C-3, A-7 | Search suggestions | M | Arrow keys and Enter work; screen reader announces the results |
| P-2a, P-2e, P-2f, C-21 | Browse: URL filters, grid/list, phone filter sheet, numbered pager | M | Filters survive refresh |
| C-11 | Hover info card | M | Desktop only; no effect on touch |
| C-4 | Mobile header and drawer | M | 390px header is one row |

## Phase 4: reader

| ID | Item | Size | Done when |
|----|------|------|-----------|
| R-1 | Settings panel with saved preferences | M | Settings survive reload |
| R-2 | Single and double page modes, RTL | L | Page turning by click, key and swipe |
| R-3 | Chapter picker; load more past 100 | M | Next chapter works past chapter 100 |
| R-4 | Auto progress, auto add to library, resume page | M | Finishing a chapter saves progress without a click |
| R-5 | Preload the next chapter | S | Next chapter's first page is shown at once |
| R-6, R-7 | Immersive bar, full screen, end card | M | Bar hides on scroll down |
| R-8, F-9 | Keyboard map and `?` help | S | All keys in the table work |

## Phase 5: library, history, chat

| ID | Item | Size | Done when |
|----|------|------|-----------|
| P-5a–c, C-38, C-39 | Library tabs, cover cards, sort | M | Tabs in the URL; Continue opens the reader |
| A-2, C-10 | Store; bookmark mark on cards | M | Cards show the mark with no extra request |
| P-6 | Reading history (local) | S | The last 50 chapters are listed with Resume |
| P-7a, C-40–C-42 | Chat rooms list, manga room header, grouping, new-messages pill | M | A manga room links back to its page |
| C-33 | Bookmark status dropdown | S | Status changes from the manga page in 2 clicks |

## Phase 6: quality and extras

| ID | Item | Size | Done when |
|----|------|------|-----------|
| A-15, A-16 | Playwright smoke tests and node unit tests | M | 6 scenarios pass against docker compose |
| A-6, A-9–A-11 | Accessibility pass | M | Keyboard-only run through all journeys; 320px and 200% zoom OK |
| S-6, S-7 | Self-hosted fonts with the Vietnamese subset | S | No requests to Google Fonts |
| A-4, A-5, A-14 | GET cache, abort on unmount, chunked chapter list | M | Back to a page makes no new request |
| P-8, S-4 | Settings page, light theme | M | The theme follows the system until changed |
| P-9 | Not-found page | S | Bad routes and unknown ids show it |

## Phase 7: backend links, home motion

Every row of the table below is done, end to end: gRPC core, HTTP API, CLI
and web UI. Two home page changes were asked for with it.

| ID | Item | Size | Done when |
|----|------|------|-----------|
| Backend dependencies | All ten API changes below | L | `go test ./...` passes; the web UI uses each change |
| P-1 | Ongoing series row scrolls: arrows, drag, keys | S | Arrows turn off at the ends; a drag does not open a card |
| P-1 | Spotlight advances by itself (7 s), with Pause | S | It holds on hover, focus, hidden tab and reduced motion |
| A-15 | Two more smoke scenarios | S | Browse filters from the URL; a release reaches the bell |

## Backend dependencies

Done in phase 7. The table stays as a record of what each UI item needed.

These UI items waited for API changes. Each is small on the server side, but
it must be agreed first because the Go API, the gRPC contract and the CLI
may all change.

| UI item | API change needed |
|---------|-------------------|
| P-2b, P-1 Recently released | `GET /manga?sort=title\|chapters\|updated\|added`; store `updated_at` on release |
| P-2c | `genre` accepts several values (AND) |
| P-2d | `starts_with` param, or `q` prefix mode |
| C-10 | `my_entry` (or a `in_library` flag) in list results when a token is sent |
| C-37 | `GET /manga/:id/related` (same genres, not in the user's library) |
| F-3 | `POST /auth/refresh` |
| F-5 | WebSocket message `{"type":"release","manga_id","chapter"}` to followers |
| R-1 direction default | `original_language` in the chapter list response |
| R-4 server history, P-6 | `GET/POST /users/history` |
| A-12 | `Cache-Control` + ETag on `/ui` static files |

## Out of scope

- Comments, ratings from all users, view counts and rankings. There is no
  data for them, and they are not part of the assignment.
- Social login (Google, AniList, MAL) and password reset by email.
- Ads, analytics and trackers. MangaDex terms forbid ads.
- Copying mangafire's brand, images or text.
