# Chapter reader

The reader is where readers spend most of their time, so it gets its own
plan. `R-` IDs are referenced from [Roadmap.md](Roadmap.md).

## Current behaviour

- Opened from the manga page with the loaded chapter list and an index
  (`reader.open(m, entry, chapters, i)` in `reader/view.js`).
- A top bar holds Back (the manga title), the chapter name, and Previous /
  Next chapter. A credit line reads "Translated by {group}. Hosted on
  MangaDex. Open on MangaDex".
- Pages come from `GET /reader/chapters/:id` and are shown as a vertical
  strip (`max-width: 820px`). The first 3 load eagerly and the rest lazily.
  A failed page shows "did not load" and a Load again button.
- Prev/next skip chapters that are only on the official site.
- `←`/`→` change chapter.
- "Mark chapter N as read" (members with a library entry) calls
  `PUT /users/progress`.

## Problems

1. Every reading choice is fixed: one mode, one width, left-to-right only.
2. Progress is saved only when the reader presses a button at the end.
3. There is no chapter picker inside the reader. Jumping means going back
   to the list.
4. The header and top bar take space while reading.
5. The next chapter starts loading only when it is opened.
6. A reader without a library entry cannot save progress at all.
7. Prev/next stop at the end of the *loaded* chapter list (100 per page),
   even when more chapters exist.

## Planned design

```
┌ reader bar (hides on scroll down, shows on scroll up or tap) ─────┐
│ ‹ Chainsaw Man   [Ch. 12: Title ▾]   ‹ Prev  Next ›   [⚙] [≡]    │
└───────────────────────────────────────────────────────────────────┘
                     ┌──────────────┐
                     │   page 1     │
                     │              │
                     └──────────────┘
                     ┌──────────────┐
                     │   page 2     │  … long strip
──────────────────────────────────────────────────────── 3 / 38 ─────
```

### R-1 Settings panel (⚙)
A side panel. Each setting is stored in `localStorage` (`mh_reader`, one
JSON object) and used as the default next time.

| Setting | Options | Default |
|---------|---------|---------|
| Reading mode | Long strip · Single page · Double page | Long strip |
| Direction (page modes) | Left to right · Right to left | Right to left for manga, left to right for others |
| Fit | Fit width · Fit height · Original | Fit width |
| Max width (long strip) | 600 / 820 / 1000 / full | 820 |
| Page gap (long strip) | 0 / 8px | 0 |
| Background | Dark · Black · Light | Dark |
| Header | Auto-hide · Always shown | Auto-hide |

The direction default comes from MangaDex's original language: `ja` means
right to left. **[needs backend]**: the chapter API must return
`original_language`. Until then the default is left to right.

### R-2 Page modes
- **Single page:** one image, fitted to the viewport. Click the left or
  right half (or `←`/`→`) to turn the page. RTL swaps the halves. Moving
  past the last page offers the next chapter.
- **Double page:** two images side by side on screens ≥ 1000px wide. The
  first page is shown alone (it is the cover).
- Both preload the next 3 pages.

### R-3 Chapter picker
`Ch. 12: Title ▾` opens a searchable list of loaded chapters, with read
ones dimmed. When the reader nears the end of the loaded list, it loads
more (`offset += 100`). This also fixes problem 7.

### R-4 Progress
- Long strip: the page is "read" when it has crossed the middle of the
  viewport (an `IntersectionObserver` on each image). A thin progress bar
  and a "3 / 38" counter show at the bottom.
- Reaching the last page marks the chapter read: `PUT /users/progress`
  with `current_chapter = floor(chapter)`. The call is debounced and never
  moves progress backwards (only if the chapter is higher than the saved
  one).
- If the title is not in the library, the first chapter read adds it with
  status `reading` (`POST /users/library`). A toast says "Added to your
  library" with an Undo button (C-23).
- The current page is kept per chapter in `localStorage`, so reopening a
  chapter goes back to the same page.
- **[needs backend, optional]** Server-side reading history, so it works
  across devices.

### R-5 Preload the next chapter
When the reader passes 70% of a chapter, call `GET /reader/chapters/:next`
and preload its first 3 images. The server already caches images (96 MB
LRU), so this also warms the cache.

### R-6 Immersive mode
- The site header and reader bar slide away on scroll down and come back on
  scroll up, on a tap in the middle third, or when the mouse moves to the
  top. Respects reduced motion.
- `F` toggles full screen (`requestFullscreen`).

### R-7 End-of-chapter card
After the last page: "End of chapter 12". It has a Next chapter button
(big), Back to chapters, Discuss in chat, and the credit line again.

### R-8 Keyboard and gestures

| Input | Long strip | Page modes |
|-------|-----------|------------|
| `←` / `→` | Previous / next chapter | Previous / next page (RTL aware) |
| `↑` / `↓`, Space | Scroll | — |
| `[` / `]` | Previous / next chapter | Previous / next chapter |
| `M` | Open the chapter picker | same |
| `S` | Open settings | same |
| `F` | Full screen | same |
| Swipe left/right | — | Turn page |

### R-9 Errors
- A page that fails retries once by itself after 2 seconds, then shows Load
  again (*Current* shows the button at once).
- If `GET /reader/chapters/:id` returns 502, the message is "MangaDex did
  not answer" with Try again. The rest of the reader stays usable.

## Rules that do not change

- The scanlation group and MangaDex are credited on every chapter, at the
  top and in the end card.
- Images always come through `/reader/chapters/:id/pages/:n`, never from
  MangaDex hosts directly.
- No ads and no tracking pixels in the reader.
