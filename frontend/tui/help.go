package tui

import (
	"fmt"
	"strings"

	"github.com/rivo/tview"
)

// helpScreen (F1): keys and the state of every connection.
type helpScreen struct {
	a    *App
	root tview.Primitive
	text *tview.TextView
}

func newHelpScreen(a *App) *helpScreen {
	s := &helpScreen{a: a}
	s.text = tview.NewTextView().SetDynamicColors(true).SetScrollable(true)
	s.text.SetBorder(true).SetTitle(" Help and status ")
	s.root = s.text
	return s
}

func (s *helpScreen) onShow() {
	s.refresh()
	s.a.tv.SetFocus(s.text)
}

func (s *helpScreen) refresh() {
	a := s.a
	var b strings.Builder
	b.WriteString("[::b]Connections[::-]\n")
	if a.user != nil {
		fmt.Fprintf(&b, "  User            %s (%s)\n", tview.Escape(a.user.Username), a.user.Role)
	}
	backend := "[red]no answer[-]"
	if a.healthOK {
		backend = "[green]" + a.health.Status + "[-]"
	}
	fmt.Fprintf(&b, "  HTTP (Gin)      %s  %s\n", a.cfg.HTTPURL, backend)
	fmt.Fprintf(&b, "  Catalog (gRPC)  %s  (the backend calls it; reported by /api/health)\n", a.health.Catalog)
	fmt.Fprintf(&b, "  TCP sync        %s  %s\n", a.cfg.TCPAddr, tview.Escape(a.syncState))
	fmt.Fprintf(&b, "  UDP notify      %s  %s\n", a.cfg.UDPAddr, a.udpState)
	ws := "not connected"
	if a.chat != nil {
		ws = "room #" + a.chatRoom
	}
	fmt.Fprintf(&b, "  WebSocket chat  %s/ws  %s  (%d users online)\n\n", a.cfg.HTTPURL, ws, a.health.ChatUsers)

	b.WriteString(`[::b]Keys everywhere[::-]
  F1 / Alt+1   help and status          F2 / Alt+2   manga search
  F3 / Alt+3   my library               F4 / Alt+4   chat
  F5 / Alt+5   notifications            Ctrl+L       log out
  Ctrl+C       quit                     Tab          next field
  Esc          back / cancel a dialog

[::b]Manga (F2)[::-]    type in Search, Enter searches; arrows pick, Enter opens; / back to Search
[::b]Details[::-]       a add to library, u update chapter, r release a chapter (admin), Esc back
[::b]Library (F3)[::-]  u update chapter, s change status, Enter details, g reload
[::b]Chat (F4)[::-]     Enter on a room joins it, "Go to" takes any manga id, type and Enter sends
[::b]Notify (F5)[::-]   Enter or s subscribes / unsubscribes to new-chapter notices

If a key like F1 is taken by the terminal (VS Code), use Alt+number instead.`)
	s.text.SetText(b.String())
}
