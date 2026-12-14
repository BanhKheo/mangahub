# Pages and layouts

Every screen, what it is for, its layout, and what changes. The wireframes
are at desktop width (1240px content). Phone layouts are described under
each one. `P-` IDs are referenced from [Roadmap.md](Roadmap.md).

Routes use the hash router planned in [UX-Flows.md](UX-Flows.md#routing).

| Route | Page | Who |
|-------|------|-----|
| `#/` | Home | Everyone |
| `#/browse?q=&genre=&status=&sort=&page=` | Browse / search results | Everyone |
| `#/manga/:id` | Manga page | Everyone |
| `#/read/:mangaId/:chapterId` | Reader | Members |
| `#/library?status=` | My library | Members |
| `#/history` | Reading history | Members |
| `#/chat/:room?` | Chat | Members |
| `#/settings` | Settings | Members |
| anything else | Not found | Everyone |

---

## P-1 Home (new; today Browse is the home)

The home page is for discovery. It answers "what should I read?" in one
screen.

```
┌ header ───────────────────────────────────────────────────────────┐
│ ┌ Spotlight (featured, auto-advance 7 s, pause, arrows) ─────────┐ │
│ │  big blurred cover bg │ cover │ status · genres                 │ │
│ │                       │       │ TITLE                            │ │
│ │                       │       │ 2-line description               │ │
│ │                       │       │ [Start reading] [Bookmark]  ‹ › │ │
│ └────────────────────────────────────────────────────────────────┘ │
│ Continue reading (members only)                         View all → │
│ [card][card][card][card][card][card]  ← horizontal row              │
│ Ongoing series                                               ‹ ›   │
│ [card][card][card][card][card][card]                                │
│ Recently released (admin releases)  [needs backend]                 │
│ [row][row][row] in 3 columns                                        │
│ Browse by genre                                                     │
│ (Action)(Romance)(Fantasy)(Comedy)(Drama)(Horror) …                 │
└ footer ────────────────────────────────────────────────────────────┘
```

- **Spotlight:** 5 titles. Until the backend can rank them, take the 5
  ongoing titles with the most chapters. It advances every 7 seconds (asked
  for in phase 7; the first draft had no auto-advance). A Pause button
  stops it, and it also holds while the pointer is over it, while focus is
  inside it, while it is off screen and while the tab is hidden. With
  reduced motion it starts paused. Arrows, dots, ← → keys and a swipe
  move it; only those manual moves are announced to screen readers. On
  phones it becomes a single card with the cover on top.
- **Ongoing series:** every ongoing title, most chapters first, in one row
  that scrolls sideways: arrow buttons (off at either end), mouse drag
  (the click that ends a drag does not open a card), and ← → keys when the
  row has focus.
- **Continue reading:** the member's library entries with status
  `reading`, newest first. Each shows "Ch. N" as the next chapter. The
  section is hidden for guests and when the list is empty.
- **Recently released:** `GET /manga?sort=updated`, keeping only titles
  whose `updated_at` is later than `added_at`. The section stays hidden
  until an admin releases a chapter.
- **Browse by genre:** chips linking to `#/browse?genre=X`.

## P-2 Browse / search results (Current: the Browse tab)

```
│ All manga · 182 titles                                              │
│ [Genre ▾] [Status ▾] [Sort: Title A–Z ▾]  [A B C … Z #]   [⊞][≡]   │
│ [card][card][card][card][card][card]                                │
│ [card][card][card][card][card][card]                                │
│                     ‹ 1 2 3 … 8 ›                                   │
```

Changes:
- **P-2a** Filters are kept in the URL, so Back and refresh keep them.
- **P-2b** Sort options: Title A–Z (works today if the API sorts by
  title). Most chapters, Recently updated and Newest added are
  **[needs backend]** (`sort` param).
- **P-2c** Several genres at once, combined with AND **[needs backend]**.
  Until then the select stays single.
- **P-2d** An A–Z letter strip. It is a client-side prefix on `q`, or
  better, a `starts_with` param **[needs backend]**.
- **P-2e** Grid/list view toggle. The list view uses the compact row with
  the description.
- **P-2f** On phones the filters go into a bottom sheet behind a "Filters
  (2)" button.
- **P-2g** Remove the "Ongoing series" shelf from this page. It moves to
  Home.

## P-3 Manga page (Current, built in the last phase)

```
│ ‹ Home                                                              │
│ ┌cover┐ (Ongoing)(Action)(Drama)               │ Recommended   ‹ › │
│ │     │ TITLE                                   │ [row]             │
│ │     │ Author · 44 chapters · read 12/44       │ [row]             │
│ └─────┘ [Start reading ][Bookmark ▾][💬][⤴][⚡] │ [row]             │
│ Description… Show more                          │ [row]             │
│ Chapters                                        │                   │
│ [🌐 English ▾] 71 in English   [🔍 Ch. no.][↓]   │                   │
│ ▸ Volume 2                                      │                   │
│ ▾ Volume 1                                      │                   │
│   Ch. 3   Title …            Group     Continue │                   │
│   Ch. 2   Title …            Group              │                   │
```

Changes: C-31 to C-37 in [UI-Components.md](UI-Components.md#manga-page-parts),
plus:
- **P-3a** A blurred, darkened copy of the cover as the page-top
  background (about 320px tall, fading into `--bg`), as mangafire does.
  It must be decorative only: `aria-hidden`, with no text contrast
  depending on it.
- **P-3b** "Start reading" always names the chapter: "Start reading
  ch. 1", "Continue ch. 13".
- **P-3c** An info block with Author, Status, Chapters, Genres and "On
  MangaDex ↗" (when matched).
- **P-3d** The chapter list shows what MangaDex really holds:
  - **Every upload is a row.** MangaDex often has several uploads of one
    chapter (two groups, or a fan and an official release); each shows
    its group, or its publisher.
  - **Official releases** have no pages on MangaDex, only a link: their
    row says "Read on MANGA Plus ↗" (the publisher's name, from the link)
    and opens in a new tab. On phones it says "MANGA Plus ↗".
  - **Readable here** (shown only when some chapters are official-only)
    hides those rows.
  - **Languages:** the menu marks a language MangaDex has no chapters in
    "(none)". An empty list names the languages MangaDex does have, with a
    button for one this site offers ("Show Tiếng Việt chapters").
  - In the reader, next and previous go by chapter number, past other
    uploads of the same chapter, and keep to the same group when it has
    the next chapter.

## P-4 Reader
See [Reader.md](Reader.md).

## P-5 My library (Current, list grouped by status)

```
│ My library                                                          │
│ [Reading 4][Plan to read 2][Completed 1][On hold][Dropped]  [⊞][≡]  │
│ [card ▓▓▓░ Ch.12/44][card …][card …]                                │
```

- **P-5a** Status tabs with counts (C-39), and the tab kept in the URL.
- **P-5b** Cover grid cards with a progress bar (C-38). "Continue" opens
  the reader at the next chapter.
- **P-5c** Sort: last updated, title, progress.
- **P-5d** The "synced over TCP" message stays as a small caption, because
  it shows the protocol for the course demo.

## P-6 Reading history (new)

- **P-6a** A list of the last 50 chapters opened: cover, title, "Ch. N ·
  2 hours ago", and Resume. It is stored client-side
  (`localStorage mh_history`) at first. Moving it to the server is
  **[needs backend]**.

## P-7 Chat (Current)

- **P-7a** Room list on the left: `#general` and the rooms of manga in the
  library. Messages in the middle. Online users on the right. On phones,
  rooms and users go into drawers.
- **P-7b** C-40 to C-42.

## P-8 Settings (new)

- **P-8a** Theme (dark / light / system).
- **P-8b** Reader defaults: mode, fit, direction, default chapter language.
- **P-8c** Account: username, email (read-only), Log out from this device.

## P-9 Not found (new)

- **P-9a** "This page does not exist", with "Go to home" and the search
  box. It is used for bad routes and for a manga id that returns 404.

## P-10 Sign-in dialog (Current)

The two-panel dialog. See C-28 to C-30. It stays a dialog, not a page, so
the guest keeps their place. A direct `#/login` route opens it over Home.
