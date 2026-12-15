package tui

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mangahub/frontend/tui/client"
	"mangahub/pkg/models"
)

// libraryScreen (F3): the user's reading list. It changes live when another
// session of the same user saves progress (TCP progress_updated).
type libraryScreen struct {
	a       *App
	root    tview.Primitive
	table   *tview.Table
	entries map[string]client.Entry
	order   []string // manga ids in table order
	loaded  bool
	loading int
}

func newLibraryScreen(a *App) *libraryScreen {
	s := &libraryScreen{a: a, entries: map[string]client.Entry{}}
	s.table = tview.NewTable().SetSelectable(true, false).SetFixed(1, 0)
	s.table.SetBorder(true).SetTitle(" My library  (u chapter, s status, Enter details, g reload) ")
	s.table.SetSelectedFunc(func(row, _ int) {
		if e, ok := s.selected(); ok {
			a.details.open(e.MangaID)
		}
	})
	s.table.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Rune() {
		case 'u':
			if e, ok := s.selected(); ok {
				s.askChapter(e.MangaID, e.MangaTitle, e.CurrentChapter, e.TotalChapters)
			}
		case 's':
			if e, ok := s.selected(); ok {
				s.askStatus(e)
			}
		case 'g':
			s.load()
		default:
			return ev
		}
		return nil
	})
	help := tview.NewTextView().SetDynamicColors(true).SetText(
		" [gray]Changes saved in another TUI or the web app appear here at once over TCP; the version column only grows.[-]")
	s.root = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.table, 0, 1, true).
		AddItem(help, 1, 0, false)
	s.render()
	return s
}

// reset forgets the previous user's library.
func (s *libraryScreen) reset() {
	s.entries = map[string]client.Entry{}
	s.loaded = false
	s.render()
}

func (s *libraryScreen) onShow() {
	if !s.loaded {
		s.load()
	}
	s.a.tv.SetFocus(s.table)
}

func (s *libraryScreen) load() {
	s.loaded = true
	s.loading++
	n := s.loading
	s.a.flash("yellow", "Loading your library...")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		items, err := s.a.api.Library(ctx)
		s.a.ui(func() {
			if n != s.loading || s.a.user == nil {
				return
			}
			if err != nil {
				s.loaded = false
				s.a.flash("red", "Cannot load the library: %s", apiErr(err))
				return
			}
			s.entries = map[string]client.Entry{}
			for _, e := range items {
				s.entries[e.MangaID] = e
			}
			s.render()
			if len(items) == 0 {
				s.a.flash("yellow", "Your library is empty. Open a manga (F2) and press a to add it.")
			} else {
				s.a.flash("green", "%d titles in your library.", len(items))
			}
		})
	}()
}

// put stores an entry unless an entry with a newer version is already
// there: answers and pushes can arrive in either order.
func (s *libraryScreen) put(e client.Entry) bool {
	if old, ok := s.entries[e.MangaID]; ok && old.Version > e.Version {
		return false
	}
	if old, ok := s.entries[e.MangaID]; ok && e.MangaTitle == "" {
		e.MangaTitle = old.MangaTitle
	}
	s.entries[e.MangaID] = e
	s.render()
	return true
}

// applyRemote handles a TCP push from another session of this user.
func (s *libraryScreen) applyRemote(u models.ProgressUpdate) {
	e := client.Entry{
		MangaID: u.MangaID, MangaTitle: u.MangaTitle, Status: u.Status,
		CurrentChapter: u.Chapter, TotalChapters: u.TotalChapters, Version: u.Version, UpdatedAt: u.Timestamp,
	}
	if old, ok := s.entries[u.MangaID]; ok {
		e.Rating = old.Rating
	}
	if !s.put(e) {
		return
	}
	title := u.MangaTitle
	if title == "" {
		title = u.MangaID
	}
	s.a.flash("aqua", "Synced over TCP from %s: %s -> chapter %d (%s), version %d.", u.Source, title, u.Chapter, u.Status, u.Version)
	s.a.details.refreshIfShowing(u.MangaID, &e)
}

func (s *libraryScreen) render() {
	sel, _ := s.table.GetSelection()
	var selID string
	if sel >= 1 && sel <= len(s.order) {
		selID = s.order[sel-1]
	}
	s.order = s.order[:0]
	for id := range s.entries {
		s.order = append(s.order, id)
	}
	sort.Slice(s.order, func(i, j int) bool {
		a, b := s.entries[s.order[i]], s.entries[s.order[j]]
		return strings.ToLower(a.MangaTitle) < strings.ToLower(b.MangaTitle)
	})

	s.table.Clear()
	for c, h := range []string{"Title", "Status", "Chapter", "Total", "Version", "Updated"} {
		s.table.SetCell(0, c, tview.NewTableCell(h).SetTextColor(tcell.ColorYellow).SetSelectable(false))
	}
	for i, id := range s.order {
		e, r := s.entries[id], i+1
		title := e.MangaTitle
		if title == "" {
			title = id
		}
		total := "?"
		if e.TotalChapters > 0 {
			total = strconv.Itoa(int(e.TotalChapters))
		}
		updated := ""
		if e.UpdatedAt > 0 {
			updated = time.Unix(e.UpdatedAt, 0).Format("02/01 15:04:05")
		}
		s.table.SetCell(r, 0, tview.NewTableCell(title).SetMaxWidth(40).SetExpansion(1))
		s.table.SetCell(r, 1, tview.NewTableCell(e.Status))
		s.table.SetCell(r, 2, tview.NewTableCell(strconv.Itoa(int(e.CurrentChapter))).SetAlign(tview.AlignRight))
		s.table.SetCell(r, 3, tview.NewTableCell(total).SetAlign(tview.AlignRight))
		s.table.SetCell(r, 4, tview.NewTableCell(strconv.FormatInt(e.Version, 10)).SetAlign(tview.AlignRight))
		s.table.SetCell(r, 5, tview.NewTableCell(updated))
		if id == selID {
			sel = r
		}
	}
	if len(s.order) == 0 {
		s.table.SetCell(1, 0, tview.NewTableCell("(empty)").SetTextColor(tcell.ColorGray).SetSelectable(false))
		return
	}
	if sel < 1 || sel > len(s.order) {
		sel = 1
	}
	s.table.Select(sel, 0)
}

func (s *libraryScreen) selected() (client.Entry, bool) {
	r, _ := s.table.GetSelection()
	if r < 1 || r > len(s.order) {
		return client.Entry{}, false
	}
	return s.entries[s.order[r-1]], true
}

// ids lists the manga in the library, for the chat room list.
func (s *libraryScreen) ids() []string { return append([]string(nil), s.order...) }

// askChapter asks for the chapter read and saves it.
func (s *libraryScreen) askChapter(id, title string, current, total int32) {
	label := "Chapter: "
	if total > 0 {
		label = fmt.Sprintf("Chapter (0-%d): ", total)
	}
	s.a.prompt("Update "+title, label, strconv.Itoa(int(current)), func(text string) {
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil {
			s.a.flash("red", "%q is not a chapter number.", text)
			return
		}
		ch := int32(n)
		s.save(id, title, &ch, nil)
	})
}

func (s *libraryScreen) askStatus(e client.Entry) {
	s.a.choose(fmt.Sprintf("Status of %q (now %s):", e.MangaTitle, e.Status), statuses, func(i int) {
		st := statuses[i]
		s.save(e.MangaID, e.MangaTitle, nil, &st)
	})
}

// save sends the change; the backend checks the chapter against the
// catalog and answers 400 when it is out of range.
func (s *libraryScreen) save(id, title string, chapter *int32, status *string) {
	s.a.flash("yellow", "Saving %s...", title)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		e, err := s.a.api.UpdateProgress(ctx, id, chapter, status)
		s.a.ui(func() {
			if s.a.user == nil {
				return
			}
			if err != nil {
				s.a.flash("red", "Not saved: %s", apiErr(err))
				return
			}
			s.put(e)
			s.a.details.refreshIfShowing(id, &e)
			s.a.flash("green", "Saved %s: chapter %d, %s (version %d). Other sessions are told over TCP.", title, e.CurrentChapter, e.Status, e.Version)
		})
	}()
}
