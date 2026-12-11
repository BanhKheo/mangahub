# UI style

The visual rules for every screen. The tokens live in `:root` at the top of
`frontend/web/static/style.css`. Components use the tokens and never raw
values, except inside a cover or a page image.

The direction is a **dark reading room**. A night-navy background lets the
cover art carry the colour. One blue marks every action, and the type is
plain and modern. Pages stay calm so the manga art stands out.

## 1. Colour

### Current tokens

| Token | Value | Use |
|-------|-------|-----|
| `--bg` | `#12151c` | Page background |
| `--bg-2` | `#171b24` | Header, dialogs |
| `--surface` | `#1e2330` | Inputs, chapter rows, cards, empty covers |
| `--raised` | `#272d3c` | Hover, chips, inputs inside dialogs |
| `--ink` | `#e8ebf1` | Main text |
| `--muted` | `#98a0b3` | Secondary text, icons |
| `--line` | `#2b3242` | Borders, dividers |
| `--accent` | `#4d7fff` | Primary buttons, links, focus ring, the chapter count on cards |
| `--accent-ink` | `#ffffff` | Text on the accent |
| `--accent-soft` | `#1d2a4d` | Selected or "in library" backgrounds |
| `--ok` | `#4cc38a` | Ongoing, online |
| `--warn` | `#e8a849` | Hiatus, connecting |
| `--danger` | `#ff6b5e` | Errors, destructive actions |
| `--tone` | `#343b4d` | Screentone dots on placeholder covers |

### Planned changes

- **S-1 Name every hard-coded colour.** These values sit in components today:
  - `#c3c9d6`, used for secondary bright text. It becomes `--ink-2`.
  - `#c9cede`, used for descriptions. It is merged into `--ink-2`.
  - `#6c7488`, used for chapters already read. It becomes `--ink-3`.
  - `#8be3b6` and `#ffd08a`, the badge text colours. They become `--ok-ink` and `--warn-ink`.
  - `#b9cbff`, the "in library" text. It becomes `--accent-ink-soft`.
- **S-2 Add a status scale.** Each catalogue status gets one colour, used
  everywhere: badges, chips and the library. `ongoing` → `--ok`,
  `completed` → `--accent`, `hiatus` → `--warn`, `cancelled` → `--danger`.
  Today `completed` and `cancelled` have no colour.
- **S-3 Contrast check.** Every text/background pair must reach WCAG AA:
  4.5:1 for body text and 3:1 for large text and icons. `--muted` on
  `--surface` is about 5.9:1 and passes. `--ink-3` must stay at 4.5:1 or
  more on `--surface`, so check it before use.
- **S-4 Light theme (optional, late).** Use the same token names with
  different values under `[data-theme="light"]`. A toggle in the user menu
  saves the choice to `localStorage` (`mh_theme`). Until someone toggles it,
  the theme follows `prefers-color-scheme`. Only tokens change, never
  component CSS.

## 2. Typography

**Current:** Geist for text and Geist Mono for numbers. Both load from Google
Fonts with `display=swap`. Body text is 15px/1.55.

| Role | Size | Weight | Notes |
|------|------|--------|-------|
| Page title (manga h1) | `clamp(28px, 4vw, 42px)` | 700 | letter-spacing −0.03em |
| Section heading (h2) | 22–28px | 650–700 | letter-spacing −0.02em |
| Card title | 15px | 600 | 2-line clamp |
| Body | 15px | 400 | `text-wrap: pretty` |
| Meta / small | 12–14px | 400–600 | muted |
| Numbers (chapters, counts, times) | inherit | 400–500 | Geist Mono, `tabular-nums` |

### Planned changes

- **S-5 Type scale tokens.** Add `--fs-xs` (12), `--fs-sm` (13),
  `--fs-md` (15), `--fs-lg` (17), `--fs-xl` (22), `--fs-2xl` (28) and
  `--fs-display` (clamp 28–42). Replace the loose sizes.
- **S-6 Self-host the fonts.** Put the two variable `woff2` files in
  `static/fonts/` with an `@font-face` rule. Then the UI works offline (lab
  demo without internet) and sends no request to Google. Keep the system
  stack as a fallback.
- **S-7 Vietnamese text.** Check that the font subset covers Vietnamese
  diacritics, because chapter languages include `vi`. If not, load the
  `vietnamese` subset.

## 3. Spacing and layout

**Current:** values are written by hand: 4, 6, 8, 10, 12, 14, 16, 18, 20,
24, 28, 32, 40, 44, 48. The page is a max 1240px wrapper with 20px gutters,
16px below 720px.

### Planned changes

- **S-8 Spacing scale.** `--sp-1` 4, `--sp-2` 8, `--sp-3` 12, `--sp-4` 16,
  `--sp-5` 24, `--sp-6` 32, `--sp-7` 48, `--sp-8` 64. Odd values (6, 10,
  14, 18) round to the nearest step unless a component needs them for
  alignment.
- **S-9 Breakpoints as named values.** Today we have 480, 520, 620, 680,
  720, 760, 860 and 1000px, which is too many. Reduce them to four, written
  in a comment at the top of the CSS and used everywhere:

  | Name | Width | Layout change |
  |------|-------|---------------|
  | `sm` | ≤ 480px | Phone: one column, header icons only |
  | `md` | ≤ 760px | Large phone / small tablet: dialogs stack, filters in a sheet |
  | `lg` | ≤ 1000px | Tablet: the manga page side column moves below |
  | `xl` | > 1000px | Desktop |

## 4. Shape, elevation and motion

| Token | Value | Use |
|-------|-------|-----|
| `--r-cover` | 8px | Covers, thumbnails |
| `--r-ctl` | 10px | Buttons, inputs, chapter rows |
| `--r-box` | 14px | Panels, chat log |
| dialog | 16px | Dialogs (to become `--r-dialog`) |
| pill | 999px | Pill buttons, chips, search |
| `--shadow` | `0 18px 50px rgba(0,0,0,.45)` | Dialogs, toasts, the manga cover |
| `--ease` | `cubic-bezier(.2,.7,.2,1)` | All transitions |

Motion rules (*Current*, keep them):

- A button lifts 1px on hover and scales to 0.98 when pressed.
- A card lifts 2px on hover, and its cover zooms to 1.03 inside its frame.
- Dialogs and toasts rise 10px over 0.25s when they appear.
- `prefers-reduced-motion: reduce` turns off all transitions and animations.

### Planned changes

- **S-10 Skeleton shimmer.** One `.skeleton` class with a slow (1.6s)
  gradient sweep, used while loading (see
  [UI-Components.md](UI-Components.md#skeleton)). With reduced motion it is a
  flat block.
- **S-11 Page transition.** A 150ms fade when the route changes, so a page
  swap does not flash. No slide animations.

## 5. Icons

**Current:** inline SVG with a 24px viewBox, stroke 2, round caps,
`currentColor`. The paths are written in `index.html` and in `ICONS` in
`manga/detail.js`.

- **S-12 One icon set.** Move every path into `static/icons.js` as
  `icon(name)`, so the paths are not copied around. Keep the outline style
  (Lucide-like, drawn by us or MIT-licensed). Planned names: `search`,
  `chevron-left`, `chevron-right`, `book`, `bookmark`, `chat`, `bolt`,
  `globe`, `sort`, `settings`, `list`, `x`, `user`, `bell`, `eye`,
  `eye-off`, `menu`, `filter`, `check`, `share`.
- Icon-only buttons always have an `aria-label`. When the meaning is not
  obvious they also get a `title`.

## 6. Writing style in the UI

- Use sentence case everywhere ("Start reading", not "Start Reading").
- A button is a verb, with an object when it helps: "Add to library",
  "Mark chapter 12 as read".
- An error says what happened and what to do next: "MangaDex did not
  answer. Try again in a minute."
- A number with its unit: "71 chapters", "Ch. 12".
- English is the UI language. Chapter language names show in their own
  language ("Tiếng Việt").
