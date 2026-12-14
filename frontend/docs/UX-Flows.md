# UX flows

How people move through MangaHub: who can do what, how the login gate works,
how URLs map to screens, and how loading, empty and error states behave.
`F-` IDs are referenced from [Roadmap.md](Roadmap.md).

## 1. Guests and members

| Action | Guest | Member | Enforced by |
|--------|-------|--------|-------------|
| Browse, search, filter | ✓ | ✓ | — |
| Open a manga page, see covers and the chapter list | ✓ | ✓ | — |
| Read a chapter | → sign-in | ✓ | UI gate + `GET /reader/chapters/:id` needs a JWT |
| Bookmark / library | → sign-in | ✓ | UI gate + `/users/*` needs a JWT |
| Chat | → sign-in | ✓ | UI gate + WebSocket token |
| Release a chapter | ✗ | admin only | `403` from the API |

*Current* gate: `requireLogin(reason, action)` in `app.js`. A guest sees the
sign-in dialog with a reason ("Sign in to read X ch. 1."). After a
successful login or register, `action` runs, so the guest lands where they
were going. Closing the dialog cancels the action.

Planned:
- **F-1 Keep the pending action across register.** This works today, but
  add a test for it.
- **F-2 Session expiry.** On a `401` from an authenticated call, `send()`
  logs out and shows "Your session expired". Change it so it **reopens the
  sign-in dialog and then retries the call** instead of dropping the user
  on Browse.
- **F-3 Expiry warning.** The token's `expires_at` is known. Five minutes
  before it expires, show a toast with "Stay signed in", which calls
  `POST /auth/refresh` and stores the new token. The toast stays until the
  token expires.

## 2. Routing

*Current:* pages are shown and hidden in place. The URL never changes, so:

- refresh always returns to Browse,
- Back leaves the site,
- a manga or chapter cannot be shared or bookmarked.

**F-4 Hash router.** `static/router.js`, about 80 lines, with no library.

- `route(pattern, handler)` registers routes such as `"/manga/:id"`.
- `navigate(path, {replace})` sets `location.hash`.
- On `hashchange`, it matches the route and calls the handler with params
  and query.
- Hash URLs are used because the Go server serves one `index.html` at
  `/ui/`, and hash URLs need no server rewrite rule.
- The route table is in [UI-Pages.md](UI-Pages.md).
- `show(page)` in `app.js` becomes the handler output. Tab buttons become
  `<a href="#/...">`.
- Member routes (`#/library`, `#/read/...`, `#/chat`) opened by a guest
  show the sign-in dialog over the previous page (or over Home on first
  load). After login they continue to the route.
- Scroll position: going back to Browse or a manga page puts the scroll
  where it was (kept per route in memory).
- The page `<title>` changes per route: "Chainsaw Man · MangaHub",
  "Ch. 12 · Chainsaw Man · MangaHub".

## 3. Main journeys

### First visit (guest)
Home → a card → manga page (sees chapters) → "Start reading ch. 1" →
sign-in dialog ("Sign in to read …") → Create one → register → the reader
opens chapter 1.

### Returning reader (member)
Home → "Continue reading" row → reader at the next chapter → at the end of
the chapter it is marked read automatically ([Reader.md](Reader.md#progress))
→ "Next chapter".

### Find a specific title
Type in the header search → suggestions (C-3) → Enter for full results, or
pick a suggestion → manga page.

### Talk about a title
Manga page → Discuss → `#/chat/<manga-id>` → room header with the manga
(C-40).

### Admin release (course demo)
Admin opens a manga → ⚡ Release → toast "Chapter 45 released; followers
notified over UDP" → followers' CLI clients get the UDP notice, and the chat
shows a system line.
- **F-5 Web notification bell.** Members see a bell in the header with
  unread releases for titles in their library. They come over
  `/ws/notify` as `{"type":"release",...}`. A release also shows a toast
  with "Open". The last 30 notices are kept per user in `localStorage`;
  opening the bell marks them read.

## 4. Loading, empty and error states

Every view that fetches data has all four states designed:

| View | Loading | Empty | Error |
|------|---------|-------|-------|
| Home rows | 6 card skeletons per row | Hide the row | Hide the row, log to console |
| Browse grid | 12 card skeletons | "No manga match these filters" + Clear filters | "Cannot reach the server" + Try again |
| Manga page | Head skeleton + 8 row skeletons | — | 404 → Not found page; other → Try again |
| Chapter list | 8 row skeletons | "No {language} chapters… try another language" (*Current*) | 404 "not on MangaDex" (*Current*); 502 "MangaDex did not answer" + Try again |
| Reader pages | Grey page blocks at 3:4.3 | — | Per page "did not load" + Load again (*Current*) |
| Library | 6 card skeletons | "Your library is empty" + Browse manga | Try again |
| Chat | "Connecting…" pill (*Current*) | "No messages yet. Say hello." | "Offline", with automatic reconnect (*Current*) |

- **F-6** Replace every "Loading…" text with skeletons (C-25).
- **F-7** Every error state has a Try again button that re-runs the same
  request.
- **F-8** Show "You are offline" when `navigator.onLine` is false. Hide it
  on `online` and retry what failed.

## 5. Keyboard

| Key | Where | Action |
|-----|-------|--------|
| `/` | anywhere | Focus the header search |
| `Esc` | dialog, menu, suggestions | Close |
| `←` `→` | reader | Previous / next page or chapter (respects RTL) |
| `↑` `↓` | search suggestions | Move |
| `?` | anywhere | Show the shortcut list |

- **F-9** Add `/` and `?`. The others are *Current* or come with the
  reader work.
