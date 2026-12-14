# MangaHub web UI: design and improvement plan

This folder is the plan for the next phases of the web frontend
(`frontend/web/static`). It records how the UI looks and works today, and
what should change. Each change has a reason and a definition of done.

Status: **draft for review**. Nothing in these files is built yet unless it
is marked *Current*.

## Files

| File | What it covers |
|------|----------------|
| [UI-Style.md](UI-Style.md) | Design tokens: colour, type, spacing, radius, elevation, motion, icons. Rules for using them. |
| [UI-Components.md](UI-Components.md) | Every UI component: its anatomy, states, markup/JS contract, and the planned changes. |
| [UI-Pages.md](UI-Pages.md) | Every page and dialog: layout wireframes, content, and what changes. |
| [UX-Flows.md](UX-Flows.md) | Guest and member journeys, the login gate, URL routing, loading, empty and error states. |
| [Reader.md](Reader.md) | The chapter reader: reading modes, settings, preloading, progress saving, keyboard. |
| [Frontend-Architecture.md](Frontend-Architecture.md) | Code structure, conventions, state, API layer, CSS organisation, accessibility, performance, testing. |
| [Roadmap.md](Roadmap.md) | The ordered backlog. It groups the work into phases, notes backend dependencies and gives acceptance criteria. |

## Reference site

[mangafire.to](https://mangafire.to/) is the reference for **layout and
interaction patterns only**. Examples are the header search, scrolling
shelves, the cover grid with a status badge and chapter count, the manga page
with a Recommended column, the reader's settings panel and the split sign-in
dialog.

We do **not** copy its name, logo, artwork, copy or colours. MangaHub keeps
its own palette and brand, and every image comes from the MangaHub catalogue
through MangaDex.

## Constraints that shape every decision

1. **No build step.** The UI is plain ES modules and CSS. The Go binary
   embeds it (`frontend/web/embed.go`) and serves it at `/ui`. Any new file
   must work when served as-is. There is no npm, bundler or framework.
2. **The backend decides what is possible.** Features that need data the API
   does not have are marked **[needs backend]** and listed in
   [Roadmap.md](Roadmap.md#backend-dependencies). Examples: sorting by
   popularity, view counts and recently updated lists.
3. **MangaDex terms.** Chapters are fan translations hosted on MangaDex.
   Every chapter must credit its scanlation group and MangaDex. The site
   must not show ads. Images are proxied by our server and never hot-linked.
4. **Course project.** The UI is also a demo of the network protocols (HTTP,
   WebSocket, TCP sync, UDP notifications, gRPC). Where it helps the demo,
   the UI shows which protocol did the work, for example "synced over TCP".

## How to review

Read [Roadmap.md](Roadmap.md) first: it is the short version. Then open the
file behind any item you want to question. Every item has an ID (for
example `R-3`) so feedback can point at it.
