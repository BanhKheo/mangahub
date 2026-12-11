# Frontend architecture

How the web UI code is organised, the rules every change follows, and the
quality bar for accessibility, performance and testing. `A-` IDs are
referenced from [Roadmap.md](Roadmap.md).

## 1. Current structure

```
frontend/web/
├─ embed.go              Go embed of static/ (served at /ui)
└─ static/
   ├─ index.html         All page sections and dialogs, written in HTML
   ├─ style.css          One stylesheet (~510 lines), sections by comment
   ├─ app.js             Wiring: pages, show(), requireLogin, logout, render
   ├─ ui.js              $, el(), toast(), formData()
   ├─ session.js         token + user in localStorage
   ├─ api/http.js        request(): fetch + JSON + HTTPError
   ├─ auth/              api.js (login/register), view.js (dialog)
   ├─ manga/             api.js, browse.js (card, browse), detail.js (manga page), ui.js (cover)
   ├─ reader/            api.js (chapters, chapter, coverURL), view.js
   ├─ library/           api.js, view.js
   └─ chat/              socket.js (WebSocket + reconnect), view.js
```

Pattern: each feature folder has `api.js` (calls only) and `view.js`
(DOM). `bindX({deps})` wires a view and returns a small object or
function. Dependencies are passed in, never imported across features, so
`app.js` is the only place that knows every feature.

Rules that stay:
- No framework, no bundler, no npm. Plain ES modules work in every modern
  browser.
- All user data goes through `textContent` (`el(..., {text})`). The only
  `innerHTML` is for fixed SVG path strings written in our code.
- `el()` skips `null` children. `replaceChildren`/`append` do **not**, so
  `.filter(Boolean)` the list first.

## 2. Problems

1. `app.js` mixes routing, the header, auth state and page switching.
2. `index.html` holds every page's markup, so features are split between
   HTML and JS.
3. `style.css` is one file. Finding a component's rules means scrolling.
4. `detail.js` (~250 lines) does the manga page, the chapter list and
   recommendations together.
5. There is no shared state. Each view re-fetches the manga, and the
   library is not known when cards render.
6. There are no frontend tests. Checks are manual or through Playwright by
   hand.

## 3. Target structure

```
static/
├─ index.html            Shell only: header, <main id="view">, footer, dialogs root
├─ app.js                Boot: session, router, header, routes
├─ routing/router.js     Hash router (A-1)
├─ store.js              Small shared state + events (A-2)
├─ icons/icons.js        icon(name), fillIcons() (S-12); favicon.svg
├─ ui/                   Shared components
│  ├─ dom.js             $, el, formData (from ui.js)
│  ├─ toast.js  skeleton.js  empty.js  confirm.js  field.js  tabs.js  pager.js
├─ api/                  http.js + one file per resource (moved from features)
├─ pages/                One module per route: home.js browse.js manga.js reader.js
│                        library.js history.js chat.js settings.js notfound.js
├─ features/             Parts used by several pages: card.js mangaRow.js
│                        chapterList.js authDialog.js userMenu.js search.js
└─ css/
   ├─ tokens.css         :root tokens, themes
   ├─ base.css           reset, type, focus, buttons, inputs
   ├─ components.css     chips, cards, rows, toasts, dialogs, skeletons
   └─ pages.css          per-page layout (sections by page)
```

- **A-1 Router.** See [UX-Flows.md](UX-Flows.md#routing). Each page module
  exports `mount(params, query) → { unmount? }`. It builds its DOM into
  `#view`, so page markup moves out of `index.html` into the page module.
- **A-2 Store.** A plain object with `get/set/subscribe`: `session`,
  `library` (a Map of manga id → entry, loaded once after login),
  `settings`. Cards read `library` for the bookmark mark (C-10) without
  extra requests.
- **A-3 Split CSS** into four files, loaded with four `<link>` tags. They
  are small and HTTP/2 keeps this cheap. Optionally use `@layer tokens,
  base, components, pages` so order is explicit.
- **A-4 Request cache.** `api/http.js` gets a small GET cache (30s TTL by
  URL, cleared on login/logout and after any write). Then going back to a
  page does not re-fetch.
- **A-5 Request cancelling.** Page modules pass an `AbortSignal` to their
  requests. `unmount` aborts them, which replaces the `forId !== m.id`
  checks in `detail.js`.

Migration order: router → move one page at a time (browse, manga, reader,
library, chat) → split CSS → shared components. The UI keeps working after
every step. One page per commit.

## 4. Conventions

- **Files:** lowercase, one main export per file, named after it.
- **DOM ids:** used only by the page that owns them, as `#page-part`. Shared
  components use classes.
- **CSS classes:** short, by component (`.card`, `.card-title`). State uses
  `.is-x` or ARIA attributes (`[aria-selected=true]`), not new classes.
- **Errors:** every `await` of an API call is in `try/catch`, and errors go
  to `toast(err.message, "error")` or the view's error state. Never
  swallow an error without a comment saying why.
- **Comments:** say why, not what. Each file starts with one comment on
  its role.
- **Text:** follows the writing rules in [UI-Style.md](UI-Style.md#6-writing-style-in-the-ui).

## 5. Accessibility (target: WCAG 2.2 AA)

*Current:* skip link, visible focus ring, labelled icon buttons, a polite
live region for toasts, `role=progressbar` on library bars, reduced motion,
and native `<dialog>` (focus trap and Escape).

Planned:
- **A-6** On each route change, move focus to the page `h1` and update the
  title. Screen readers then hear the new page.
- **A-7** Search suggestions follow the ARIA combobox pattern (C-3).
- **A-8** Tabs follow the ARIA tabs pattern (C-20).
- **A-9** Every image has proper `alt`: the cover is `alt=""` when the
  title is next to it, and a reader page is "Page 3 of 38".
- **A-10** Check 200% zoom and a 320px width: no horizontal scroll, and
  nothing cut off.
- **A-11** Touch targets are at least 44×44px. Round buttons are 40px
  today, so raise them to 44px.

## 6. Performance budget

| Metric | Budget | Notes |
|--------|--------|-------|
| JS (all modules) | ≤ 60 KB uncompressed | ~38 KB today |
| CSS | ≤ 40 KB | ~25 KB today |
| First load requests | ≤ 15 before images | Self-hosted fonts (S-6) remove 2 third-party hosts |
| LCP on Home (local) | ≤ 1.5 s | The first spotlight cover is `fetchpriority="high"`, not lazy |
| CLS | ≤ 0.05 | Covers keep their aspect ratio; skeletons have the real sizes |

- **A-12** `/ui` static files carry an ETag and answer `304` to
  `If-None-Match`. HTML, CSS and JS use `no-cache` (always revalidate, so a
  deploy shows at once); fonts and icon files use `max-age=86400`.
- **A-13** Images: covers are lazy below the fold, use
  `decoding="async"`, and are already 256px wide from the proxy.
- **A-14** Long chapter lists (C-36): render rows in chunks of 100 with
  "Show more". Do not build 1,000 rows at once.

## 7. Testing

- **A-15 Smoke tests with Playwright** in `frontend/web/e2e/`, run by hand
  or in CI against `docker compose up`. They are the only npm use, kept
  out of the served files. Scenarios:
  1. Guest opens Home, opens a manga and sees the chapter list.
  2. Guest clicks Start reading, registers, and lands in the reader.
  3. Member bookmarks a title, which appears in the library.
  4. Reader: next chapter, then progress is saved.
  5. Chat: send a message and see it come back.
  6. 390px width: no horizontal scroll on any page.
  7. Browse: several genres, sort and letter are read from the URL.
  8. An admin release reaches a follower's bell.
- **A-16 Unit tests** for pure functions (router matching, chapter sort and
  filter, progress rules) with `node --test`. No browser is needed.
- **A-17 Lint by hand:** before each commit, the browser console must show
  no errors on any page.
