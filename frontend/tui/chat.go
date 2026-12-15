package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mangahub/frontend/tui/client"
	"mangahub/pkg/models"
)

// chatScreen (F4): WebSocket discussion rooms. A room is "general" or a
// manga id; the server checks the id with the catalog.
type chatScreen struct {
	a     *App
	root  tview.Primitive
	rooms *tview.List
	room  *tview.InputField
	log   *tview.TextView
	users *tview.TextView
	input *tview.InputField
	dial  bool // a connection attempt is running
}

func newChatScreen(a *App) *chatScreen {
	s := &chatScreen{a: a}
	s.rooms = tview.NewList().ShowSecondaryText(false)
	s.rooms.SetBorder(true).SetTitle(" Rooms ")
	s.rooms.SetSelectedFunc(func(_ int, name, _ string, _ rune) { s.join(name) })
	s.room = tview.NewInputField().SetLabel("Go to: ").SetPlaceholder("manga id")
	s.room.SetDoneFunc(func(k tcell.Key) {
		if k == tcell.KeyEnter {
			if r := strings.TrimSpace(s.room.GetText()); r != "" {
				s.room.SetText("")
				s.join(r)
			}
		}
	})
	s.log = tview.NewTextView().SetDynamicColors(true).SetWordWrap(true).SetScrollable(true)
	s.log.SetBorder(true).SetTitle(" Chat ")
	// No SetChangedFunc: tview calls it on another goroutine. Writers call
	// ScrollToEnd themselves, on the event loop.
	s.users = tview.NewTextView().SetDynamicColors(true)
	s.users.SetBorder(true).SetTitle(" Online ")
	s.input = tview.NewInputField().SetLabel("> ").SetPlaceholder("type a message and press Enter")
	s.input.SetDoneFunc(func(k tcell.Key) {
		if k == tcell.KeyEnter {
			s.send()
		}
	})

	left := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.rooms, 0, 1, true).
		AddItem(s.room, 1, 0, false)
	middle := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.log, 0, 1, false).
		AddItem(s.input, 1, 0, false)
	flex := tview.NewFlex().
		AddItem(left, 24, 0, true).
		AddItem(middle, 0, 1, false).
		AddItem(s.users, 20, 0, false)
	// Tab cycles rooms -> room box -> message box.
	order := []tview.Primitive{s.rooms, s.room, s.input}
	flex.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		step := 0
		switch ev.Key() {
		case tcell.KeyTab:
			step = 1
		case tcell.KeyBacktab:
			step = len(order) - 1
		default:
			return ev
		}
		for i, p := range order {
			if p.HasFocus() {
				a.tv.SetFocus(order[(i+step)%len(order)])
				return nil
			}
		}
		a.tv.SetFocus(s.input)
		return nil
	})
	s.root = flex
	return s
}

func (s *chatScreen) reset() {
	s.log.Clear()
	s.users.Clear()
	s.dial = false
}

func (s *chatScreen) onShow() {
	s.listRooms()
	if s.a.chat == nil && !s.dial {
		s.join("general")
	}
	s.a.tv.SetFocus(s.input)
}

// listRooms offers general plus every manga in the library.
func (s *chatScreen) listRooms() {
	s.rooms.Clear()
	for _, r := range append([]string{"general"}, s.a.library.ids()...) {
		s.rooms.AddItem(r, "", 0, nil)
	}
}

// join opens the WebSocket the first time and switches rooms afterwards.
func (s *chatScreen) join(room string) {
	if s.a.chat != nil {
		if room == s.a.chatRoom {
			s.a.tv.SetFocus(s.input)
			return
		}
		if err := s.a.chat.Switch(room); err != nil {
			s.a.flash("red", "Chat: %s", shortErr(err))
		}
		s.a.tv.SetFocus(s.input)
		return
	}
	if s.dial {
		return
	}
	s.dial = true
	s.a.flash("yellow", "Connecting to the chat (WebSocket)...")
	ctx, token := s.a.session, s.a.token
	go func() {
		c, err := client.DialChat(client.WSURL(s.a.api.Base()), token, room)
		s.a.ui(func() {
			s.dial = false
			if ctx.Err() != nil {
				if c != nil {
					c.Close()
				}
				return
			}
			if err != nil {
				s.a.flash("red", "Chat unavailable: %s", shortErr(err))
				return
			}
			s.a.chat = c
			s.a.refreshChrome()
		})
		if err != nil || ctx.Err() != nil {
			return
		}
		c.Run(client.ChatEvents{
			Joined: func(j models.ChatJoinedReply) {
				s.a.ui(func() {
					if ctx.Err() == nil {
						s.joined(j)
					}
				})
			},
			Message: func(m models.ChatMessage) {
				s.a.ui(func() {
					if ctx.Err() == nil {
						s.line(m)
					}
				})
			},
			Error: func(msg string) {
				s.a.ui(func() {
					if ctx.Err() == nil {
						fmt.Fprintf(s.log, "[red]! %s[-]\n", tview.Escape(msg))
						s.a.flash("red", "Chat: %s", msg)
					}
				})
			},
			Closed: func(err error) {
				s.a.ui(func() {
					if ctx.Err() != nil || s.a.chat != c {
						return
					}
					s.a.chat, s.a.chatRoom = nil, ""
					fmt.Fprintf(s.log, "[red]-- disconnected; pick a room to reconnect --[-]\n")
					s.a.flash("red", "Chat connection closed.")
					s.a.refreshChrome()
				})
			},
		})
	}()
}

func (s *chatScreen) joined(j models.ChatJoinedReply) {
	s.a.chatRoom = j.Room
	s.log.Clear()
	s.log.SetTitle(" Chat #" + j.Room + " ")
	fmt.Fprintf(s.log, "[gray]-- you joined #%s (%d earlier messages) --[-]\n", tview.Escape(j.Room), len(j.History))
	for _, m := range j.History {
		s.line(m)
	}
	s.log.ScrollToEnd()
	s.showUsers(j.Users)
	for i := 0; i < s.rooms.GetItemCount(); i++ {
		if name, _ := s.rooms.GetItemText(i); name == j.Room {
			s.rooms.SetCurrentItem(i)
		}
	}
	s.a.flash("green", "Joined #%s.", j.Room)
	s.a.refreshChrome()
}

func (s *chatScreen) showUsers(users []models.ChatUser) {
	s.users.Clear()
	for _, u := range users {
		fmt.Fprintf(s.users, "%s\n", tview.Escape(u.Username))
	}
}

func (s *chatScreen) line(m models.ChatMessage) {
	at := time.Unix(m.Timestamp, 0).Format("15:04")
	if m.Timestamp == 0 {
		at = time.Now().Format("15:04")
	}
	text := tview.Escape(m.Message)
	switch m.Type {
	case models.ChatSystem:
		fmt.Fprintf(s.log, "[gray]%s * %s[-]\n", at, text)
	case models.ChatPM:
		fmt.Fprintf(s.log, "[fuchsia]%s %s -> %s: %s[-]\n", at, tview.Escape(m.Username), tview.Escape(m.To), text)
	default:
		color := "white"
		if s.a.user != nil && m.Username == s.a.user.Username {
			color = "aqua"
		}
		fmt.Fprintf(s.log, "%s [%s::b]%s[-::-]: %s\n", at, color, tview.Escape(m.Username), text)
	}
	s.log.ScrollToEnd()
}

func (s *chatScreen) send() {
	text := strings.TrimSpace(s.input.GetText())
	if text == "" {
		return
	}
	if s.a.chat == nil {
		s.a.flash("red", "Not connected to the chat; pick a room first.")
		return
	}
	if len([]rune(text)) > models.MaxChatMessage {
		s.a.flash("red", "A message can have at most %d characters.", models.MaxChatMessage)
		return
	}
	if err := s.a.chat.Send(text); err != nil {
		s.a.flash("red", "Chat: %s", shortErr(err))
		return
	}
	s.input.SetText("")
}
