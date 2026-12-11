# Claude design sources

This folder records the outside design guidance used to restyle the web frontend
(`frontend/web/static`). The copied files are kept unchanged, so you can trace
each design decision back to its source.

## Files copied here

| File | Copied from |
|---|---|
| `claude-design/claude-design.md` | `D:\CODE\Claude\Claude-Install-List\Prompt-Usage\system_prompts_leaks\Anthropic\claude-design\claude-design.md` |
| `claude-design/skills/frontend-design/SKILL.md` | same folder, `skills/frontend-design/SKILL.md` |
| `claude-design/skills/hi-fi-design/SKILL.md` | same folder, `skills/hi-fi-design/SKILL.md` |

Nothing else from that folder was used. The starter components (device frames,
deck stage) and the other skills were not needed for a web app.

## What was taken from each source

### `claude-design.md`
- **Content Guidelines**: no filler, avoid AI-slop tropes (gradient backgrounds,
  emoji, left-border accent cards, overused fonts). The old violet gradient on
  covers was removed for this reason.
- **Minimum contrast**: 4.5:1 for text. Muted grey is `#5f5f5f` on white and
  `#a3a3a3` on `#121212`.
- **Minimum scales**: hit targets of at least 44px. Every button, input and
  select is `min-height: 44px`.
- **CSS**: `text-wrap: pretty` and `balance`, grid and flex with `gap`
  everywhere, fluid layouts with `minmax(0, 1fr)` instead of fixed widths.
- **Additional design guidance**: keep text the user wrote verbatim (the login
  headline and the protocol line are unchanged). Use an RNG for a few design
  decisions so the result is not the same as every other design. Here the
  taste-skill dealer made that choice (see below).

### `skills/frontend-design/SKILL.md`
- Pick a clear direction grounded in the subject. The direction here is
  **manga print**: paper white, sumi ink, and the non-photo blue pencil that
  manga artists sketch with.

### `skills/hi-fi-design/SKILL.md`
- Start from the existing design context instead of from scratch. The existing
  markup, ids and JS modules were kept, and only the visual layer and a few
  markup hooks changed.
- Use a placeholder rather than a bad drawing. Manga without cover art get a
  screentone placeholder (dots, fine dots, hatching, speed lines or solid ink,
  picked from the manga id). They do not get drawn artwork.

## taste-skill (`/taste-skill:design-taste-frontend`)

- **Dealt, not chosen**: palette `white-link-blue` ("Sheet and biro") and type
  `geist` (Geist and Geist Mono), from `start.mjs deal --page software --trade saas`.
- **Applied**: one token system, one button pair, one radius scale, a hover
  layer (cards lift 2px, covers zoom 1.03 inside their frame, underlines draw,
  buttons step and press), one entrance on load, a visible focus ring, a skip
  link, `prefers-reduced-motion` respected, and no violet.
- **Not applied**: the marketing-page gate (photo hero, one section per screen,
  stock photographs). MangaHub is a signed-in app with browse, library and chat
  views, not a company landing page, so those checks do not fit.

## Manga details in the UI

- The login screen is laid out as one manga page. Five panels describe the five
  protocols, and they ink in right to left, the order a manga page is read.
- Chat messages are speech bubbles. A private message is a dashed "whisper"
  bubble, the way manga draws whispering. System lines are narration boxes.
- Toasts are narration boxes with an offset shadow. The detail dialog backdrop
  is a halftone screen.

## Redesign: open browse, login on demand (mangafire.to as layout reference)

The UI was later reworked so guests can use the site without an account.
mangafire.to was used as a reference for layout only. No branding, assets or
copy were taken from it.

- **Workflow**: everyone lands on Browse. Guests can search, filter and open
  manga details. Reading chapters, adding to the library, the Library tab and
  chat open a login/register dialog that names the reason. After login the
  action the guest asked for runs straight away. The server enforces the same
  rule: `/reader/manga/:id/chapters` and `/reader/chapters/:id` return 401
  without a token.
- **Patterns taken from the reference**: a dark theme, a search pill in the
  header, a "Sign in" pill, a horizontal "Ongoing series" shelf with arrow
  buttons, a cover grid with a status badge and "Ch. N" above the title, and a
  pill pager.
- This replaces the manga-page login screen described above. The chat bubbles
  and the narration-box toasts are kept.

### Sign-in dialog and manga page (from user screenshots of mangafire.to)

- **Sign in**: a two-panel dialog. A tilted wall of catalogue covers sits on the
  left, with "Welcome back" and the reason the dialog opened. The form is on the
  right, with "Don't have an account? Create one" to switch forms. There are no
  Google, AniList or MyAnimeList buttons, no "Forgot password" link and no
  captcha, because MangaHub has none of these. On phones the cover wall becomes
  a short banner above the form.
- **Manga page**: the detail popup is now a full page. It has a back link,
  cover, status and genre chips, title, author and chapter count, and the
  actions Start reading or Continue, Bookmark (adds to the library), Discuss and
  admin Release. Below come the description with "Show more", your progress, and
  the chapter list (language, chapter-number search, sort order). A
  "Recommended" column shows titles from the same first genre.
- Guests can see the chapter list; opening a chapter asks them to sign in. On
  the server only `GET /reader/chapters/:id` (the page list) needs a token.
