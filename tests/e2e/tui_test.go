package e2e

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"mangahub/frontend/tui"
)

// term is one TUI drawn on a tcell simulation screen, driven by key presses.
type term struct {
	t      *testing.T
	name   string
	screen tcell.SimulationScreen
	app    *tui.App
	done   chan error
}

func openTUI(t *testing.T, s *system, name string) *term {
	t.Helper()
	sc := tcell.NewSimulationScreen("UTF-8") // tview calls Init, which sets 80x25
	app := tui.New(tui.Config{HTTPURL: s.httpURL, TCPAddr: s.tcpAddr, UDPAddr: s.udpAddr, Device: name}).SetScreen(sc)
	tm := &term{t: t, name: name, screen: sc, app: app, done: make(chan error, 1)}
	go func() { tm.done <- app.Run() }()
	tm.wait("MangaHub - log in")
	sc.SetSize(170, 40) // the next draw uses the new size
	t.Cleanup(func() {
		tm.key(tcell.KeyCtrlC)
		select {
		case <-tm.done:
		case <-time.After(5 * time.Second):
			t.Errorf("%s: the TUI did not quit", name)
		}
	})
	return tm
}

// text copies the screen on the TUI's event loop: GetContents returns the
// screen's own cells, which the next draw changes.
func (tm *term) text() string {
	got := make(chan string, 1)
	tm.app.Do(func() {
		cells, w, h := tm.screen.GetContents()
		var b strings.Builder
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if r := cells[y*w+x].Runes; len(r) > 0 {
					b.WriteRune(r[0])
				} else {
					b.WriteByte(' ')
				}
			}
			b.WriteByte('\n')
		}
		got <- b.String()
	})
	select {
	case text := <-got:
		return text
	case <-time.After(2 * time.Second):
		return ""
	}
}

// wait fails the test unless want shows up on the screen within 10 seconds.
func (tm *term) wait(want string) {
	tm.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(tm.text(), want) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	tm.t.Fatalf("%s: %q never appeared. Screen:\n%s", tm.name, want, tm.text())
}

func (tm *term) key(k tcell.Key) {
	tm.screen.InjectKey(k, 0, tcell.ModNone)
	time.Sleep(30 * time.Millisecond)
}

func (tm *term) typ(text string) {
	for _, r := range text {
		tm.screen.InjectKey(tcell.KeyRune, r, tcell.ModNone)
	}
	time.Sleep(30 * time.Millisecond)
}

func (tm *term) login(user, pass string) {
	tm.t.Helper()
	tm.typ(user)
	tm.key(tcell.KeyTab)
	tm.typ(pass)
	tm.key(tcell.KeyTab) // email
	tm.key(tcell.KeyTab) // Login button
	tm.key(tcell.KeyEnter)
	tm.wait("Search:")
	tm.wait("TCP ● sess_")
}

// TestAcceptanceTUI drives two TUIs of one user through the demo: search,
// add, update (synced to the other TUI over TCP), a UDP chapter notice and
// WebSocket chat.
func TestAcceptanceTUI(t *testing.T) {
	s := start(t)
	s.register(t, "tuiuser")
	a := openTUI(t, s, "tui-a")
	b := openTUI(t, s, "tui-b")

	// Wrong password: the TUI says so and stays on the login page.
	a.typ("tuiuser")
	a.key(tcell.KeyTab)
	a.typ("wrongpass1")
	a.key(tcell.KeyTab)
	a.key(tcell.KeyTab)
	a.key(tcell.KeyEnter)
	a.wait("invalid username or password (HTTP 401)")
	a.key(tcell.KeyBacktab) // email
	a.key(tcell.KeyBacktab) // password
	for range len("wrongpass1") {
		a.key(tcell.KeyBackspace2)
	}
	a.typ("secret123")
	a.key(tcell.KeyTab)
	a.key(tcell.KeyTab)
	a.key(tcell.KeyEnter)
	a.wait("Search:")
	b.login("tuiuser", "secret123")

	// A: search, open, add to the library.
	a.wait("2 results.")
	a.typ("/")
	a.typ("one piece")
	a.key(tcell.KeyEnter)
	a.wait("1 results.")
	a.key(tcell.KeyEnter)
	a.wait("Not in your library.")
	a.typ("a")
	a.wait("Add \"One Piece\" to your library as:")
	a.key(tcell.KeyEnter) // plan_to_read
	a.wait("Added One Piece to your library (plan_to_read).")

	// B sees it in its library.
	b.key(tcell.KeyF3)
	b.wait("One Piece")

	// A: an out-of-range chapter is refused, a valid one is saved and B
	// gets it over TCP.
	a.key(tcell.KeyF3)
	a.wait("1 titles in your library.")
	a.typ("u")
	a.wait("Chapter (0-1100)")
	a.key(tcell.KeyCtrlU)
	a.typ("5000")
	a.key(tcell.KeyEnter)
	a.wait("Not saved:")
	a.typ("u")
	a.key(tcell.KeyCtrlU)
	a.typ("42")
	a.key(tcell.KeyEnter)
	a.wait("Saved One Piece: chapter 42")
	b.wait("Synced over TCP from")
	b.wait("chapter 42 (reading), version 2")

	// B subscribes to UDP notices; the admin releases chapter 1101.
	b.key(tcell.KeyF5)
	b.wait("Subscribe")
	b.key(tcell.KeyEnter)
	b.wait("UDP ● subscribed")
	if code := s.call(t, "POST", "/api/admin/manga/one-piece/release", s.adminToken(t), nil, nil); code != http.StatusOK {
		t.Fatalf("release: %d", code)
	}
	b.wait("NEW CHAPTER (UDP): One Piece chapter 1101 is out!")

	// Chat over WebSocket.
	a.key(tcell.KeyF4)
	a.wait("Joined #general.")
	b.key(tcell.KeyF4)
	b.wait("Joined #general.")
	a.typ("hello from tui-a")
	a.key(tcell.KeyEnter)
	b.wait("tuiuser: hello from tui-a")

	// Log out goes back to the login page.
	a.key(tcell.KeyCtrlL)
	a.wait("MangaHub - log in")
}
