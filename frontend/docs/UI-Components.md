# UI components

Every reusable piece of the web UI. For each component: what it is for, its
anatomy, its states, where it lives today, and what should change. IDs
starting with `C-` are referenced from [Roadmap.md](Roadmap.md).

All markup is built with `el(tag, props, ...children)` from `static/ui.js`.
User data always goes in through `text:` (`textContent`) and never through
`innerHTML`.

---

## Layout

### Top bar (header)
*Current:* `index.html` `.topbar`. It holds the brand, the search pill, the
section tabs (Browse, My library, Chat) and `#who` (Sign in / Create account,
or the user's name and Log out). It sticks to the top and has a blurred
background.

Planned:
- **C-1 User menu.** Replace the name and Log out with an avatar button
  (the first letter of the username in a circle). It opens a menu with My
  library, Reading history, Settings (theme, reader defaults), and Log out.
  The admin pill goes inside the menu.
- **C-2 Genre menu.** A "Genres" button opens a panel of all genres in a
  4-column grid. Picking one goes to Browse with that genre filter.
- **C-3 Search suggestions.** Typing 2+ characters shows up to 5 matches
  under the search pill: cover thumbnail, title and "Ch. N". Uses
  `GET /manga?q=` with a 250ms debounce. Enter goes to the full results.
  Arrow keys move through the list and Escape closes it. It follows the ARIA
  combobox pattern.
- **C-4 Mobile header.** At ≤ 480px show the brand, a search icon that
  expands the search, and a menu icon. The tabs move into a drawer.

### Footer
*Current:* none.
- **C-5 Footer.** Holds the brand, a one-line description, links (Browse,
  Library, Chat, API docs), and the credit line: "Chapters and covers are
  provided by MangaDex and its scanlation groups. MangaHub is a university
  project and hosts no images." The MangaDex credit is required.

### Section (shelf)
*Current:* `.shelf` with `.shelf-head` (h2, optional count, optional
controls) and content.
- Keep it. **C-6** Add an optional "View all →" link on the right of the
  head.

---

## Manga display

### Cover
*Current:* `cover(m)` in `manga/ui.js`. It is an `<img>` from
`/reader/manga/:id/cover`. If loading fails, it is replaced by a screentone
placeholder (5 tones picked from the id hash, showing the title's first
letter).

Planned:
- **C-7** Add `width`/`height` attributes (256×341), or rely on the existing
  `aspect-ratio: 3/4` everywhere, to stop layout shift.
- **C-8** Add a `size` option (`sm` 60px, `md` card, `lg` manga page) so
  small thumbnails can use the same element.

### Manga card
*Current:* `card(m, openManga)` in `manga/browse.js`. It is a `button.manga`:
the cover frame with a status badge, then "Ch. N" in the accent colour, a
title clamped to 2 lines, and the author.

States: default, hover (lift and cover zoom), focus-visible ring.

Planned:
- **C-9 Make it a link.** Render it as `<a href="#/manga/:id">` once
  routing exists ([UX-Flows.md](UX-Flows.md#routing)). Then middle-click,
  "open in new tab" and copying the link work.
- **C-10 Library mark.** For a member, a small bookmark icon on the cover
  if the title is in their library. **[needs backend]** The list endpoint
  does not return `my_entry` today.
- **C-11 Hover info card (desktop only).** After a 400ms hover, show a
  popover next to the card. It holds the description (4 lines), genres, the
  status and chapter count, and "Start reading" and "Bookmark" buttons.
  This is a mangafire pattern. Touch devices skip it.

### Compact row (Recommended, search suggestions)
*Current:* `.rec` in `manga/detail.js`. It has a 60px cover, a 2-line
title, and "Genre · Ch. N" in mono.
- **C-12** Extract it into `manga/ui.js` as `mangaRow(m, {onOpen})` so
  Recommended, search suggestions and "Continue reading" share it.

### Status badge, chip, pill
*Current:*
- `.badge`: on a cover, dark glass, status text.
- `.chip`: a genre or status tag on the manga page (`.chip.status` has a
  coloured dot).
- `.tag`: an older outlined tag, no longer used.
- `.pill`: chat connection state and the admin label.

Planned:
- **C-13** Remove `.tag`. Use `.chip` for all tags and `.badge` only on
  images. The status colours come from S-2 in
  [UI-Style.md](UI-Style.md#planned-changes).
- **C-14** Make genre chips links to Browse filtered by that genre.

---

## Controls

### Buttons
*Current* variants:

| Class | Look | Use |
|-------|------|-----|
| (none) | Surface fill, border | Secondary action |
| `.primary` | Accent fill | The main action of a view (one per view) |
| `.pill-btn` | Fully rounded | Header actions, manga page actions, pager |
| `.pill-btn.ghost` | No fill until hover | Low-weight actions ("Create account", "Remove") |
| `.round` | 40–46px circle, icon only | Arrows, sort, discuss, admin release |
| `.icon-btn` | No border, big glyph | Dialog close |
| `.link` | Text, accent colour | "Show more", "Create one" |
| `.back` | Muted text with chevron | Back to the previous page |

States: hover, active (pressed), focus-visible, disabled (40% opacity).

Planned:
- **C-15 Loading state.** `button.busy`, with `aria-busy="true"` and a
  spinner in place of the icon. It is set while a request runs so a double
  click cannot send twice (login, Save, Add to library).
- **C-16 Danger variant.** `.danger` for "Remove from library", and it asks
  for confirmation (C-27).

### Inputs and selects
*Current:* 44px tall, `--surface` fill, accent border on focus.
`.select-pill` and `.find-pill` wrap a select or input with a leading icon.

Planned:
- **C-17 Field component.** `field({label, input, hint, error})` renders
  the label, control, hint and error message. The control gets
  `aria-describedby` and `aria-invalid`. It is used by the auth and settings
  forms.
- **C-18 Password field.** Adds a show/hide eye button and a Caps Lock
  warning.
- **C-19 Custom dropdown (optional).** A styled menu for language and sort
  instead of the native `<select>`. Only do this if the native one looks
  wrong in the dark theme on Windows. Native is fine for accessibility.

### Segmented control / tabs
*Current:* `.seg`, now unused after the auth redesign.
- **C-20 Tabs.** `tabs({items, value, onChange})` with
  `role="tablist"`/`tab`/`tabpanel` and arrow-key movement. Used by the
  library status tabs, "Day / Week / Month" on Most read [needs backend],
  and the reader settings.

### Pager
*Current:* Previous, "Page N of M", Next.
- **C-21 Numbered pager.** `‹ 1 2 3 … 8 ›` with the current page in the
  accent colour, plus "Go to page". It keeps the page in the URL
  (`#/browse?page=3`).

---

## Feedback

### Toast
*Current:* `toast(message, kind)` in `ui.js`. It shows in the bottom right
for 4 seconds, with a left accent bar (red for errors). The container has
`role="status"`.

Planned:
- **C-22** Errors use `role="alert"`. Info toasts stay polite.
- **C-23** An optional action button: `toast("Removed", "", {action:
  {label: "Undo", run}})`.
- **C-24** Pause the timer on hover and focus. Allow at most 3 toasts at a
  time.

### Skeleton
*Current:* none. Loading shows text ("Loading chapters from MangaDex...").
- **C-25** `skeleton(kind, count)` returns placeholder blocks shaped like
  the real content: `card`, `row` (chapter), `rec`, `text`. They are used on
  every first load. See S-10 in [UI-Style.md](UI-Style.md).

### Empty and error state
*Current:* `p.empty` with a sentence.
- **C-26** `emptyState({title, text, action})` adds a short title, the
  explanation and one button ("Clear filters", "Try again", "Browse
  manga").

### Confirm dialog
- **C-27** `confirm({title, text, confirmLabel, danger})` returns a Promise.
  It is built on `<dialog>`. It replaces any `window.confirm` and guards
  "Remove from library".

---

## Dialogs

### Sign-in / register dialog
*Current:* `#auth`, two panels: a tilted cover wall with "Welcome back" and
the reason, and the form. "Create one" and "Sign in" switch between forms.
It closes on Escape, the × button or a backdrop click. It runs the pending
action after login.

Planned:
- **C-28** Inline field errors from the API, such as "username taken" under
  the username field instead of only a toast. Use C-17.
- **C-29** A password rule hint that ticks each rule as it is met (8+
  characters, a letter, a digit).
- **C-30** Remember the last username (`mh_last_user`) and prefill it.
- Out of scope: Google/AniList/MyAnimeList buttons and "Forgot password".
  They need a backend that does not exist. Do not show dead buttons.

---

## Manga page parts

| Part | Current | Planned |
|------|---------|---------|
| Head (cover, chips, h1, meta, actions) | `renderHead()` | **C-31** Share button that copies `#/manga/:id`. **C-32** "Your rating" stars from the library entry. |
| Description | 3-line clamp and "Show more" | Keep |
| Progress box | Chapter input, status, Save, Remove | **C-33** Turn it into a compact status dropdown on the Bookmark button (as on mangafire): Reading / Completed / Plan to read / On hold / Dropped / Remove. Chapter progress is then set from the reader. |
| Chapter list | Language, find, sort, rows, Load more | **C-34** Group by volume (collapsible). **C-35** Mark the "last read" chapter with a "Continue" tag. **C-36** Virtualise or paginate past 300 rows. |
| Recommended | 6 titles of the first genre | **C-37** Arrows to page through 6 more. Mix genres and drop titles already in the library [needs backend for a better match]. |

## Reader parts
See [Reader.md](Reader.md).

## Library parts
*Current:* rows grouped by status. Each row has a title, progress bar,
"N/M", a chapter input, "+1 chapter" and rating.
- **C-38 Library card.** A cover grid card with a progress bar under the
  cover and "Continue ch. N". The list view stays as an option.
- **C-39 Status tabs** (C-20) with counts instead of stacked groups.

## Chat parts
*Current:* `.bubble` (mine on the right in the accent colour), `.pm`
whispers (dashed outline), `.system` narration boxes, online list, state
pill.
- **C-40** When the room is a manga id, show a room header with that
  manga's cover and title, linking back to the manga page.
- **C-41** Group a user's consecutive messages under one name.
- **C-42** A "new messages" pill when the log is scrolled up.
