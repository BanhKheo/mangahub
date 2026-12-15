package tui

import (
	"context"
	"strings"
	"time"

	"github.com/rivo/tview"

	"mangahub/frontend/tui/client"
)

// loginScreen is the first page: log in or register.
type loginScreen struct {
	a        *App
	root     tview.Primitive
	form     *tview.Form
	busy     bool
	username *tview.InputField
	email    *tview.InputField
	password *tview.InputField
}

func newLoginScreen(a *App) *loginScreen {
	s := &loginScreen{a: a}
	s.username = tview.NewInputField().SetLabel("Username").SetFieldWidth(30)
	s.email = tview.NewInputField().SetLabel("Email (register only)").SetFieldWidth(30)
	s.password = tview.NewInputField().SetLabel("Password").SetFieldWidth(30).SetMaskCharacter('*')
	s.form = tview.NewForm().
		AddFormItem(s.username).
		AddFormItem(s.password).
		AddFormItem(s.email).
		AddButton("Login", s.login).
		AddButton("Register", s.register).
		AddButton("Quit", a.quit)
	s.form.SetBorder(true).SetTitle(" MangaHub - log in ").SetTitleAlign(tview.AlignLeft)

	hint := tview.NewTextView().SetDynamicColors(true).SetTextAlign(tview.AlignCenter).SetText(
		"Tab / Shift+Tab move between fields, Enter presses a button, Ctrl+C quits.\n" +
			"Register needs an email; the password needs 8+ characters with a letter and a digit.")
	s.root = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(center(s.form, 64, 11), 11, 0, true).
		AddItem(hint, 2, 0, false).
		AddItem(nil, 0, 1, false)
	return s
}

func (s *loginScreen) reset() {
	s.password.SetText("")
	s.email.SetText("")
	s.busy = false
}

func (s *loginScreen) login() {
	user, pass := strings.TrimSpace(s.username.GetText()), s.password.GetText()
	if user == "" || pass == "" {
		s.a.flash("red", "Enter a username and a password.")
		return
	}
	s.submit("Logging in...", func(ctx context.Context) (client.Auth, error) { return s.a.api.Login(ctx, user, pass) })
}

func (s *loginScreen) register() {
	user, mail, pass := strings.TrimSpace(s.username.GetText()), strings.TrimSpace(s.email.GetText()), s.password.GetText()
	if user == "" || mail == "" || pass == "" {
		s.a.flash("red", "Register needs a username, an email and a password.")
		return
	}
	s.submit("Registering...", func(ctx context.Context) (client.Auth, error) { return s.a.api.Register(ctx, user, mail, pass) })
}

// submit runs the request off the event loop; the form stays usable.
func (s *loginScreen) submit(msg string, call func(context.Context) (client.Auth, error)) {
	if s.busy {
		return
	}
	s.busy = true
	s.a.flash("yellow", "%s", msg)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		out, err := call(ctx)
		s.a.ui(func() {
			s.busy = false
			if err != nil {
				s.a.flash("red", "%s", apiErr(err))
				return
			}
			s.password.SetText("")
			s.a.loggedIn(out)
		})
	}()
}
