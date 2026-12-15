package tui

import (
	"fmt"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mangahub/pkg/models"
)

// notifyScreen (F5): UDP chapter notifications. The banner in the notice
// line appears on every page when one arrives.
type notifyScreen struct {
	a      *App
	root   tview.Primitive
	state  *tview.TextView
	list   *tview.TextView
	count  int
	toggle *tview.Button
}

func newNotifyScreen(a *App) *notifyScreen {
	s := &notifyScreen{a: a}
	s.state = tview.NewTextView().SetDynamicColors(true)
	s.toggle = tview.NewButton("Subscribe").SetSelectedFunc(s.flip)
	s.list = tview.NewTextView().SetDynamicColors(true).SetScrollable(true)
	s.list.SetBorder(true).SetTitle(" Received notifications ")

	top := tview.NewFlex().
		AddItem(s.toggle, 16, 0, true).
		AddItem(nil, 2, 0, false).
		AddItem(s.state, 0, 1, false)
	flex := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(top, 1, 0, true).
		AddItem(nil, 1, 0, false).
		AddItem(s.list, 0, 1, false)
	flex.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		if ev.Rune() == 's' {
			s.flip()
			return nil
		}
		return ev
	})
	s.root = flex
	return s
}

func (s *notifyScreen) reset() {
	s.list.Clear()
	s.count = 0
	s.refresh()
}

func (s *notifyScreen) onShow() {
	s.refresh()
	s.a.tv.SetFocus(s.toggle)
}

func (s *notifyScreen) flip() {
	n := s.a.notifier
	if n == nil {
		s.a.flash("red", "No UDP socket (%s).", s.a.udpState)
		return
	}
	if n.Subscribed() {
		n.Unsubscribe()
		s.a.udpState = "unsubscribing"
	} else {
		n.Subscribe(s.a.token)
		s.a.udpState = "subscribing"
	}
	s.refresh()
	s.a.refreshChrome()
}

func (s *notifyScreen) refresh() {
	sub := s.a.notifier != nil && s.a.notifier.Subscribed()
	if sub {
		s.toggle.SetLabel("Unsubscribe")
	} else {
		s.toggle.SetLabel("Subscribe")
	}
	s.state.SetText(fmt.Sprintf("UDP %s - %s.  [gray]Enter or s toggles. You get a notice when a manga in your library gets a new chapter.[-]",
		s.a.cfg.UDPAddr, s.a.udpState))
}

// add shows a notification (the notifier already dropped duplicates).
func (s *notifyScreen) add(n models.Notification) {
	s.count++
	at := time.Unix(n.Timestamp, 0)
	if n.Timestamp == 0 {
		at = time.Now()
	}
	title := n.MangaTitle
	if title == "" {
		title = n.MangaID
	}
	fmt.Fprintf(s.list, "[yellow]%s[-]  [::b]%s[::-] chapter %d  [gray]%s[-]\n",
		at.Format("15:04:05"), tview.Escape(title), n.Chapter, tview.Escape(n.Message))
	s.list.ScrollToEnd()
	s.list.SetTitle(fmt.Sprintf(" Received notifications (%d) ", s.count))
	s.a.flash("fuchsia", "NEW CHAPTER (UDP): %s chapter %d is out!", title, n.Chapter)
}
