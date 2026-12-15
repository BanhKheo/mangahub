package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mangahub/frontend/tui/client"
)

// statuses are the library statuses, in the order the dialogs offer them.
var statuses = []string{"plan_to_read", "reading", "completed", "on_hold", "dropped"}

// mangaScreen (F2): search the catalog and open a title.
type mangaScreen struct {
	a      *App
	root   *tview.Flex
	query  *tview.InputField
	table  *tview.Table
	items  []client.Manga
	search int // number of the latest search: older answers are dropped
	loaded bool
}

func newMangaScreen(a *App) *mangaScreen {
	s := &mangaScreen{a: a}
	s.query = tview.NewInputField().SetLabel(" Search: ").SetPlaceholder("title, author or id - Enter to search, empty lists all")
	s.table = tview.NewTable().SetSelectable(true, false).SetFixed(1, 0)
	s.table.SetBorder(true).SetTitle(" Manga (Enter opens, / searches) ")

	s.query.SetDoneFunc(func(k tcell.Key) {
		switch k {
		case tcell.KeyEnter:
			s.run()
		case tcell.KeyTab, tcell.KeyDown:
			a.tv.SetFocus(s.table)
		}
	})
	s.table.SetSelectedFunc(func(row, _ int) {
		if row >= 1 && row <= len(s.items) {
			a.details.open(s.items[row-1].ID)
		}
	})
	s.table.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		if ev.Rune() == '/' || ev.Key() == tcell.KeyBacktab {
			a.tv.SetFocus(s.query)
			return nil
		}
		if ev.Key() == tcell.KeyUp {
			if r, _ := s.table.GetSelection(); r <= 1 {
				a.tv.SetFocus(s.query)
				return nil
			}
		}
		return ev
	})
	s.root = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.query, 1, 0, true).
		AddItem(s.table, 0, 1, false)
	return s
}

func (s *mangaScreen) onShow() {
	if !s.loaded {
		s.loaded = true
		s.run()
	}
	if len(s.items) > 0 {
		s.a.tv.SetFocus(s.table)
	} else {
		s.a.tv.SetFocus(s.query)
	}
}

// run searches in the background. Typing more while a search is out is fine:
// only the newest answer is shown.
func (s *mangaScreen) run() {
	s.search++
	n, q := s.search, strings.TrimSpace(s.query.GetText())
	s.a.flash("yellow", "Searching %q...", q)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		items, total, err := s.a.api.Search(ctx, q, 100)
		s.a.ui(func() {
			if n != s.search || s.a.user == nil {
				return
			}
			if err != nil {
				s.a.flash("red", "Search failed: %s", apiErr(err))
				return
			}
			s.fill(items)
			switch {
			case len(items) == 0:
				s.a.flash("yellow", "No manga matches %q.", q)
			case total > len(items):
				s.a.flash("green", "%d results, showing the first %d.", total, len(items))
			default:
				s.a.flash("green", "%d results.", len(items))
			}
			if len(items) > 0 && s.a.page == pageManga && !s.a.modal {
				s.a.tv.SetFocus(s.table)
			}
		})
	}()
}

func (s *mangaScreen) fill(items []client.Manga) {
	s.items = items
	s.table.Clear()
	for c, h := range []string{"ID", "Title", "Author", "Status", "Chapters", "Genres"} {
		s.table.SetCell(0, c, tview.NewTableCell(h).SetTextColor(tcell.ColorYellow).SetSelectable(false))
	}
	for i, m := range items {
		r := i + 1
		s.table.SetCell(r, 0, tview.NewTableCell(m.ID).SetMaxWidth(22))
		s.table.SetCell(r, 1, tview.NewTableCell(m.Title).SetMaxWidth(40).SetExpansion(1))
		s.table.SetCell(r, 2, tview.NewTableCell(m.Author).SetMaxWidth(22))
		s.table.SetCell(r, 3, tview.NewTableCell(m.Status))
		s.table.SetCell(r, 4, tview.NewTableCell(fmt.Sprint(m.TotalChapters)).SetAlign(tview.AlignRight))
		s.table.SetCell(r, 5, tview.NewTableCell(strings.Join(m.Genres, ", ")).SetMaxWidth(30))
	}
	s.table.Select(1, 0).ScrollToBeginning()
}

// detailsScreen shows one manga. a adds it to the library, u updates the
// chapter, r releases a chapter (admin only), Esc goes back.
type detailsScreen struct {
	a     *App
	root  tview.Primitive
	text  *tview.TextView
	manga *client.Manga
}

func newDetailsScreen(a *App) *detailsScreen {
	s := &detailsScreen{a: a}
	s.text = tview.NewTextView().SetDynamicColors(true).SetWordWrap(true)
	s.text.SetBorder(true).SetTitle(" Manga details ")
	s.text.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		if ev.Key() == tcell.KeyEscape {
			a.show(pageManga)
			return nil
		}
		if s.manga == nil {
			return ev
		}
		switch ev.Rune() {
		case 'a':
			s.add()
		case 'u':
			s.updateChapter()
		case 'r':
			s.release()
		default:
			return ev
		}
		return nil
	})
	s.root = s.text
	return s
}

func (s *detailsScreen) open(id string) {
	s.a.flash("yellow", "Loading %s...", id)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		m, err := s.a.api.Manga(ctx, id)
		s.a.ui(func() {
			if s.a.user == nil {
				return
			}
			if err != nil {
				s.a.flash("red", "Cannot open %s: %s", id, apiErr(err))
				return
			}
			s.show(m)
			s.a.flash("green", "Opened %s.", m.Title)
			if !s.a.modal {
				s.a.show(pageDetails)
			}
		})
	}()
}

func (s *detailsScreen) show(m client.Manga) {
	s.manga = &m
	var b strings.Builder
	fmt.Fprintf(&b, "[::b]%s[::-]  [gray](%s)[-]\n\n", tview.Escape(m.Title), m.ID)
	fmt.Fprintf(&b, "Author:    %s\n", tview.Escape(m.Author))
	fmt.Fprintf(&b, "Status:    %s\n", m.Status)
	fmt.Fprintf(&b, "Chapters:  %d\n", m.TotalChapters)
	fmt.Fprintf(&b, "Genres:    %s\n\n", tview.Escape(strings.Join(m.Genres, ", ")))
	if m.MyEntry != nil {
		fmt.Fprintf(&b, "[green]In your library:[-] %s, chapter %d of %d\n\n", m.MyEntry.Status, m.MyEntry.CurrentChapter, m.TotalChapters)
	} else {
		b.WriteString("[yellow]Not in your library.[-]\n\n")
	}
	b.WriteString(tview.Escape(m.Description))
	b.WriteString("\n\n[gray]a[-] add to library   [gray]u[-] update chapter   ")
	if s.a.user != nil && s.a.user.Role == "admin" {
		b.WriteString("[gray]r[-] release a new chapter (admin)   ")
	}
	b.WriteString("[gray]Esc[-] back")
	s.text.SetText(b.String()).ScrollToBeginning()
}

func (s *detailsScreen) add() {
	m := *s.manga
	if m.MyEntry != nil {
		s.a.flash("yellow", "%s is already in your library (%s). Press u to update the chapter.", m.Title, m.MyEntry.Status)
		return
	}
	s.a.choose(fmt.Sprintf("Add %q to your library as:", m.Title), statuses, func(i int) {
		s.a.flash("yellow", "Adding %s...", m.Title)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			e, err := s.a.api.AddToLibrary(ctx, m.ID, statuses[i])
			s.a.ui(func() {
				if err != nil {
					s.a.flash("red", "Cannot add %s: %s", m.Title, apiErr(err))
					return
				}
				s.a.library.put(e)
				s.refreshIfShowing(m.ID, &e)
				s.a.flash("green", "Added %s to your library (%s).", m.Title, e.Status)
			})
		}()
	})
}

func (s *detailsScreen) updateChapter() {
	m := *s.manga
	if m.MyEntry == nil {
		s.a.flash("yellow", "Add %s to your library first (press a).", m.Title)
		return
	}
	s.a.library.askChapter(m.ID, m.Title, m.MyEntry.CurrentChapter, m.TotalChapters)
}

func (s *detailsScreen) release() {
	if s.a.user == nil || s.a.user.Role != "admin" {
		s.a.flash("red", "Only an admin can release chapters.")
		return
	}
	m := *s.manga
	s.a.choose(fmt.Sprintf("Release chapter %d of %q?\nFollowers get a UDP notification.", m.TotalChapters+1, m.Title), []string{"Release"}, func(int) {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			out, err := s.a.api.Release(ctx, m.ID)
			s.a.ui(func() {
				if err != nil {
					s.a.flash("red", "Release failed: %s", apiErr(err))
					return
				}
				if s.manga != nil && s.manga.ID == m.ID {
					out.MyEntry = s.manga.MyEntry
					s.show(out)
				}
				s.a.flash("green", "Released chapter %d of %s.", out.TotalChapters, out.Title)
			})
		}()
	})
}

// refreshIfShowing updates the page after the user's library entry changed.
func (s *detailsScreen) refreshIfShowing(id string, e *client.Entry) {
	if s.manga == nil || s.manga.ID != id {
		return
	}
	m := *s.manga
	m.MyEntry = e
	if e != nil && e.TotalChapters > m.TotalChapters {
		m.TotalChapters = e.TotalChapters
	}
	s.show(m)
}
