// Package tui is the MangaHub terminal user interface, built with tview.
//
// Threading rule: tview widgets may only be changed on the application's
// event loop. Network work (HTTP calls, the TCP, UDP and WebSocket readers)
// runs in background goroutines and hands every screen change to the loop
// with App.ui, which wraps tview's QueueUpdateDraw. The keyboard therefore
// stays responsive while requests are in flight or events arrive.
package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"mangahub/frontend/tui/client"
	"mangahub/pkg/models"
)

// Config says where the backend is.
type Config struct {
	HTTPURL string // REST API and WebSocket, e.g. http://localhost:8080
	TCPAddr string // progress sync, e.g. localhost:9090
	UDPAddr string // chapter notifications, e.g. localhost:9091
	Device  string // name shown to the user's other sessions
}

// Page names.
const (
	pageLogin   = "login"
	pageManga   = "manga"
	pageDetails = "details"
	pageLibrary = "library"
	pageChat    = "chat"
	pageNotify  = "notify"
	pageHelp    = "help"
	pageModal   = "modal"
)

// App is the TUI. Every field below api is owned by the event loop: read
// and write it only in key handlers or inside a.ui(...).
type App struct {
	cfg  Config
	tv   *tview.Application
	api  *client.API
	main *tview.Pages

	header *tview.TextView
	notice *tview.TextView
	status *tview.TextView

	user       *client.User
	token      string
	page       string
	modal      bool
	session    context.Context // lives while the user is logged in
	endSession context.CancelFunc

	sync      *client.Sync
	syncState string
	notifier  *client.Notifier
	udpState  string
	chat      *client.Chat
	chatRoom  string
	health    client.Health
	healthOK  bool // the backend answered the last health check

	login    *loginScreen
	manga    *mangaScreen
	details  *detailsScreen
	library  *libraryScreen
	chatView *chatScreen
	notify   *notifyScreen
	help     *helpScreen
}

func New(cfg Config) *App {
	a := &App{cfg: cfg, tv: tview.NewApplication(), api: client.NewAPI(cfg.HTTPURL), main: tview.NewPages()}
	a.header = tview.NewTextView().SetDynamicColors(true)
	a.notice = tview.NewTextView().SetDynamicColors(true)
	a.status = tview.NewTextView().SetDynamicColors(true)
	a.status.SetBackgroundColor(tcell.ColorDarkSlateGray)

	a.login = newLoginScreen(a)
	a.manga = newMangaScreen(a)
	a.details = newDetailsScreen(a)
	a.library = newLibraryScreen(a)
	a.chatView = newChatScreen(a)
	a.notify = newNotifyScreen(a)
	a.help = newHelpScreen(a)
	a.main.AddPage(pageLogin, a.login.root, true, true)
	a.main.AddPage(pageManga, a.manga.root, true, false)
	a.main.AddPage(pageDetails, a.details.root, true, false)
	a.main.AddPage(pageLibrary, a.library.root, true, false)
	a.main.AddPage(pageChat, a.chatView.root, true, false)
	a.main.AddPage(pageNotify, a.notify.root, true, false)
	a.main.AddPage(pageHelp, a.help.root, true, false)

	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(a.header, 1, 0, false).
		AddItem(a.main, 0, 1, true).
		AddItem(a.notice, 1, 0, false).
		AddItem(a.status, 1, 0, false)
	a.tv.SetRoot(layout, true).SetInputCapture(a.keys)
	a.page = pageLogin
	a.syncState, a.udpState = "off", "off"
	a.refreshChrome()
	return a
}

// SetScreen draws on s instead of the terminal; tests use a simulation screen.
func (a *App) SetScreen(s tcell.Screen) *App {
	a.tv.SetScreen(s)
	return a
}

// Do runs f on the event loop (tests read the screen this way).
func (a *App) Do(f func()) { a.tv.QueueUpdate(f) }

// Run shows the TUI until the user quits.
func (a *App) Run() error {
	a.tv.SetFocus(a.login.form)
	return a.tv.Run()
}

// ui runs f on the event loop and redraws. Background goroutines must use it
// for every widget change.
func (a *App) ui(f func()) { a.tv.QueueUpdateDraw(f) }

// keys handles the global shortcuts before the focused widget sees the key.
func (a *App) keys(ev *tcell.EventKey) *tcell.EventKey {
	if ev.Key() == tcell.KeyCtrlC {
		a.quit()
		return nil
	}
	if a.user == nil || a.modal {
		return ev
	}
	alt := func(r rune) bool { return ev.Modifiers()&tcell.ModAlt != 0 && ev.Rune() == r }
	switch {
	case ev.Key() == tcell.KeyF1 || alt('1'):
		a.show(pageHelp)
	case ev.Key() == tcell.KeyF2 || alt('2'):
		a.show(pageManga)
	case ev.Key() == tcell.KeyF3 || alt('3'):
		a.show(pageLibrary)
	case ev.Key() == tcell.KeyF4 || alt('4'):
		a.show(pageChat)
	case ev.Key() == tcell.KeyF5 || alt('5'):
		a.show(pageNotify)
	case ev.Key() == tcell.KeyCtrlL:
		a.logout()
	default:
		return ev
	}
	return nil
}

// show switches to a page and gives it the focus.
func (a *App) show(page string) {
	a.page = page
	a.main.SwitchToPage(page)
	switch page {
	case pageManga:
		a.manga.onShow()
	case pageDetails:
		a.tv.SetFocus(a.details.text)
	case pageLibrary:
		a.library.onShow()
	case pageChat:
		a.chatView.onShow()
	case pageNotify:
		a.notify.onShow()
	case pageHelp:
		a.help.onShow()
	case pageLogin:
		a.tv.SetFocus(a.login.form)
	}
	a.refreshChrome()
}

// flash shows a one-line message above the status bar. color is a tview
// color name such as "green", "red" or "yellow".
func (a *App) flash(color, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	a.notice.SetText(fmt.Sprintf("[%s]%s %s[-]", color, time.Now().Format("15:04:05"), tview.Escape(msg)))
}

// loggedIn starts the session: TCP sync, UDP socket, health checks.
func (a *App) loggedIn(auth client.Auth) {
	a.user, a.token = &auth.User, auth.Token
	a.api.SetToken(auth.Token)
	a.session, a.endSession = context.WithCancel(context.Background())
	a.library.reset()
	a.notify.reset()
	a.chatView.reset()
	go a.syncLoop(a.session, auth.Token)
	go a.healthLoop(a.session)
	a.startNotifier()
	a.flash("green", "Logged in as %s (%s). F1 help, F2 manga, F3 library, F4 chat, F5 notifications.", auth.User.Username, auth.User.Role)
	a.show(pageManga)
}

func (a *App) logout() {
	if a.user == nil {
		return
	}
	name := a.user.Username
	a.endSession()
	if a.sync != nil {
		a.sync.Close()
		a.sync = nil
	}
	if a.notifier != nil {
		a.notifier.Close()
		a.notifier = nil
	}
	if a.chat != nil {
		a.chat.Close()
		a.chat = nil
	}
	a.user, a.token, a.chatRoom = nil, "", ""
	a.api.SetToken("")
	a.api.SetSession("")
	a.syncState, a.udpState = "off", "off"
	a.login.reset()
	a.show(pageLogin)
	a.flash("yellow", "%s logged out.", name)
}

func (a *App) quit() {
	if a.user != nil {
		a.endSession()
		if a.sync != nil {
			a.sync.Close()
		}
		if a.notifier != nil {
			a.notifier.Close()
		}
		if a.chat != nil {
			a.chat.Close()
		}
	}
	a.tv.Stop()
}

// syncLoop keeps the TCP progress connection open while the user is logged
// in, reconnecting after a backend restart.
func (a *App) syncLoop(ctx context.Context, token string) {
	reconnect := false // only read and written on the event loop
	for ctx.Err() == nil {
		a.ui(func() {
			if ctx.Err() == nil {
				a.syncState = "connecting"
				a.refreshChrome()
			}
		})
		s, err := client.DialSync(a.cfg.TCPAddr, token, a.cfg.Device)
		if err != nil {
			a.ui(func() {
				if ctx.Err() == nil {
					a.syncState = "retrying: " + shortErr(err)
					a.refreshChrome()
				}
			})
		} else {
			a.ui(func() {
				if ctx.Err() != nil {
					s.Close()
					return
				}
				a.sync = s
				a.api.SetSession(s.Welcome.SessionID)
				a.syncState = fmt.Sprintf("%s (%d sessions)", s.Welcome.SessionID, s.Welcome.Devices)
				if reconnect && a.library.loaded {
					// Changes saved while we were away were not pushed to us.
					a.library.load()
				}
				reconnect = true
				a.refreshChrome()
			})
			s.Run(func(u models.ProgressUpdate) {
				a.ui(func() {
					if ctx.Err() == nil {
						a.library.applyRemote(u)
					}
				})
			}, func(err error) {
				a.ui(func() {
					if ctx.Err() == nil {
						a.sync = nil
						a.api.SetSession("")
						a.syncState = "lost: " + shortErr(err)
						a.flash("red", "TCP sync connection lost (%s); reconnecting...", shortErr(err))
						a.refreshChrome()
					}
				})
			})
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// healthLoop asks /api/health every 3 seconds, so the status bar shows when
// the backend or the catalog stops.
func (a *App) healthLoop(ctx context.Context) {
	for {
		hctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		h, err := a.api.Health(hctx)
		cancel()
		a.ui(func() {
			if ctx.Err() == nil {
				a.health, a.healthOK = h, err == nil
				a.refreshChrome()
				a.help.refresh()
			}
		})
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

// startNotifier opens the UDP socket. The user subscribes on the
// notifications page (F5).
func (a *App) startNotifier() {
	n, err := client.DialNotify(a.cfg.UDPAddr)
	if err != nil {
		a.udpState = "error: " + shortErr(err)
		return
	}
	a.notifier = n
	a.udpState = "not subscribed"
	ctx := a.session
	go n.Run(func(msg models.Notification) {
		a.ui(func() {
			if ctx.Err() == nil {
				a.notify.add(msg)
			}
		})
	}, func(r models.Reply) {
		a.ui(func() {
			if ctx.Err() != nil {
				return
			}
			switch r.Type {
			case models.NotifyRegistered:
				a.udpState = "subscribed"
			case models.NotifyUnregistered:
				a.udpState = "not subscribed"
			case models.NotifyError:
				a.udpState = "error"
				a.flash("red", "UDP: %s", r.Message)
			}
			a.notify.refresh()
			a.refreshChrome()
		})
	})
}

// refreshChrome redraws the header tabs and the status bar.
func (a *App) refreshChrome() {
	var b strings.Builder
	b.WriteString("[::b] MangaHub [::-]")
	if a.user == nil {
		b.WriteString("│ not logged in")
	} else {
		fmt.Fprintf(&b, "│ [yellow]%s[-] ", tview.Escape(a.user.Username))
		for _, t := range []struct{ key, name, page string }{
			{"F2", "Manga", pageManga}, {"F3", "Library", pageLibrary}, {"F4", "Chat", pageChat},
			{"F5", "Notifications", pageNotify}, {"F1", "Help", pageHelp},
		} {
			active := a.page == t.page || (t.page == pageManga && a.page == pageDetails)
			if active {
				fmt.Fprintf(&b, "[black:yellow] %s %s [-:-] ", t.key, t.name)
			} else {
				fmt.Fprintf(&b, " [::b]%s[::-] %s  ", t.key, t.name)
			}
		}
	}
	a.header.SetText(b.String())

	dot := func(ok bool) string {
		if ok {
			return "[green]●[-]"
		}
		return "[red]●[-]"
	}
	if a.user == nil {
		a.status.SetText(fmt.Sprintf(" HTTP %s   TCP %s   UDP %s   (not connected)", a.cfg.HTTPURL, a.cfg.TCPAddr, a.cfg.UDPAddr))
		return
	}
	catalog := a.health.Catalog
	if !a.healthOK {
		catalog = "?"
	}
	ws := "off"
	if a.chat != nil {
		ws = "#" + a.chatRoom
	}
	a.status.SetText(fmt.Sprintf(" HTTP %s %s │ Catalog(gRPC) %s %s │ TCP %s %s │ UDP %s %s │ WS %s %s",
		dot(a.healthOK), map[bool]string{true: "ok", false: "down"}[a.healthOK],
		dot(a.healthOK && catalog == "ok"), catalog,
		dot(a.sync != nil), tview.Escape(a.syncState),
		dot(a.udpState == "subscribed"), a.udpState,
		dot(a.chat != nil), ws))
}

// --- small dialogs -------------------------------------------------------

// center puts p in the middle of the screen at the given size.
func center(p tview.Primitive, width, height int) tview.Primitive {
	return tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(p, height, 0, true).
			AddItem(nil, 0, 1, false), width, 0, true).
		AddItem(nil, 0, 1, false)
}

// openModal shows p over the current page; closeModal goes back.
func (a *App) openModal(p tview.Primitive, focus tview.Primitive) {
	a.modal = true
	a.main.AddPage(pageModal, p, true, true)
	a.tv.SetFocus(focus)
}

func (a *App) closeModal() {
	a.modal = false
	a.main.RemovePage(pageModal)
	a.show(a.page)
}

// choose asks the user to pick one of options (Esc cancels).
func (a *App) choose(text string, options []string, pick func(i int)) {
	m := tview.NewModal().SetText(text).AddButtons(append(options, "Cancel")).
		SetDoneFunc(func(i int, _ string) {
			a.closeModal()
			if i >= 0 && i < len(options) {
				pick(i)
			}
		})
	a.openModal(m, m)
}

// prompt asks for one line of text. Enter confirms, Esc cancels.
func (a *App) prompt(title, label, value string, done func(string)) {
	field := tview.NewInputField().SetLabel(label).SetText(value).SetFieldWidth(12)
	field.SetDoneFunc(func(k tcell.Key) {
		switch k {
		case tcell.KeyEnter:
			a.closeModal()
			done(field.GetText())
		case tcell.KeyEscape:
			a.closeModal()
		}
	})
	hint := tview.NewTextView().SetDynamicColors(true).SetText("[gray]Enter saves, Esc cancels, Ctrl+U clears[-]")
	box := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(field, 1, 0, true).
		AddItem(hint, 1, 0, false)
	box.SetBorder(true).SetTitle(" " + title + " ")
	a.openModal(center(box, 60, 4), field)
}

// shortErr keeps an error message on one short line.
func shortErr(err error) string {
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i > 0 && len(s) > 60 {
		s = s[i+2:]
	}
	if len(s) > 60 {
		s = s[:60] + "..."
	}
	return s
}

// apiErr turns an API error into the message to show, naming the status.
func apiErr(err error) string {
	if st := client.StatusOf(err); st != 0 {
		return err.Error()
	}
	return "no answer from the backend: " + shortErr(err)
}
