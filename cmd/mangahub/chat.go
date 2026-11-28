package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	gws "github.com/gorilla/websocket"
	"github.com/spf13/cobra"

	"mangahub/pkg/models"
)

const chatHelp = `Chat commands:
  /help              show this help
  /users             list online users
  /pm <user> <msg>   private message
  /manga <id>        switch to a manga's room
  /general           back to the general room
  /history           recent messages of this room
  /quit              leave the chat`

// chatConn is a joined chat connection. Writes are serialized because the
// reader goroutine and the input loop both send.
type chatConn struct {
	conn *gws.Conn
	mu   sync.Mutex
}

func (c *chatConn) send(req models.ChatRequest) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.conn.WriteJSON(req)
}

func joinChat(cfg cliConfig, room string) (*chatConn, models.ChatJoinedReply, error) {
	var joined models.ChatJoinedReply
	conn, _, err := gws.DefaultDialer.Dial(wsURL(cfg), nil)
	if err != nil {
		return nil, joined, withHint(fmt.Errorf("cannot reach the chat server at %s", wsURL(cfg)),
			"Is the server running? Start it with: mangahub server start")
	}
	c := &chatConn{conn: conn}
	if err := c.send(models.ChatRequest{Type: models.ChatJoin, Token: cfg.Token, Room: room}); err != nil {
		conn.Close()
		return nil, joined, err
	}
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, data, err := conn.ReadMessage()
	conn.SetReadDeadline(time.Time{})
	if err != nil {
		conn.Close()
		return nil, joined, err
	}
	var env models.Envelope
	json.Unmarshal(data, &env)
	if env.Type != models.ChatJoined {
		conn.Close()
		var e models.Reply
		json.Unmarshal(data, &e)
		return nil, joined, errors.New(e.Message)
	}
	json.Unmarshal(data, &joined)
	return c, joined, nil
}

func roomName(room string) string {
	if room == models.GeneralRoom {
		return "#general"
	}
	return "#" + room
}

func printChatMessage(m models.ChatMessage, me string) {
	ts := time.Unix(m.Timestamp, 0).Format("15:04")
	switch m.Type {
	case models.ChatSystem:
		fmt.Printf("[%s] * %s\n", ts, m.Message)
	case models.ChatPM:
		if strings.EqualFold(m.Username, me) {
			fmt.Printf("[%s] (pm to %s) %s\n", ts, m.To, m.Message)
		} else {
			fmt.Printf("[%s] (pm from %s) %s\n", ts, m.Username, m.Message)
		}
	default:
		fmt.Printf("[%s] %s: %s\n", ts, m.Username, m.Message)
	}
}

func chatCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "chat", Short: "Real-time chat (WebSocket)"}

	var mangaID string
	join := &cobra.Command{
		Use:     "join",
		Short:   "Join the general chat or a manga's room",
		Example: "  mangahub chat join\n  mangahub chat join --manga-id one-piece",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			fmt.Printf("Connecting to WebSocket chat server at %s...\n", wsURL(cfg))
			c, joined, err := joinChat(cfg, mangaID)
			if err != nil {
				return err
			}
			defer c.conn.Close()
			fmt.Printf("Connected to %s (%d online here)\n", roomName(joined.Room), len(joined.Users))
			if len(joined.History) > 0 {
				fmt.Println("Recent messages:")
				for _, m := range joined.History {
					printChatMessage(m, cfg.Username)
				}
			}
			fmt.Println("\nType a message and press Enter. Type /help for commands or /quit to leave.")

			done := make(chan error, 1)
			go func() { done <- readChat(c, cfg.Username) }()
			lines := make(chan string)
			go func() {
				for {
					line, err := stdin.ReadString('\n')
					if err != nil {
						close(lines)
						return
					}
					lines <- strings.TrimSpace(line)
				}
			}()
			for {
				select {
				case err := <-done:
					return fmt.Errorf("disconnected: %w", err)
				case line, ok := <-lines:
					if !ok {
						return nil
					}
					quit, err := chatInput(c, line)
					if err != nil {
						fmt.Println(err)
					}
					if quit {
						c.conn.WriteMessage(gws.CloseMessage, gws.FormatCloseMessage(gws.CloseNormalClosure, "bye"))
						fmt.Println("Leaving chat... Disconnected from chat server.")
						return nil
					}
				}
			}
		},
	}
	join.Flags().StringVar(&mangaID, "manga-id", "", "join this manga's discussion room")

	var sendRoom string
	send := &cobra.Command{
		Use:     "send <message>",
		Short:   "Send one message and leave",
		Example: "  mangahub chat send \"Great chapter!\" --manga-id one-piece",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			c, joined, err := joinChat(cfg, sendRoom)
			if err != nil {
				return err
			}
			defer c.conn.Close()
			text := strings.Join(args, " ")
			if err := c.send(models.ChatRequest{Type: models.ChatSend, Message: text}); err != nil {
				return err
			}
			// Wait for our own message to come back: that means it was broadcast.
			for {
				c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
				var m models.ChatMessage
				if err := c.conn.ReadJSON(&m); err != nil {
					return err
				}
				if m.Type == models.ChatError {
					return errors.New(m.Message)
				}
				if m.Type == models.ChatSend && strings.EqualFold(m.Username, cfg.Username) && m.Message == text {
					fmt.Printf("Sent to %s (%d online).\n", roomName(joined.Room), len(joined.Users))
					c.conn.WriteMessage(gws.CloseMessage, gws.FormatCloseMessage(gws.CloseNormalClosure, "bye"))
					return nil
				}
			}
		},
	}
	send.Flags().StringVar(&sendRoom, "manga-id", "", "send to this manga's room")

	var histRoom string
	history := &cobra.Command{
		Use:   "history",
		Short: "Show recent messages of a room",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			if histRoom == "" {
				histRoom = models.GeneralRoom
			}
			var resp struct {
				Room     string               `json:"room"`
				Messages []models.ChatMessage `json:"messages"`
			}
			if err := newAPI(cfg).do("GET", "/chat/history?room="+url.QueryEscape(histRoom), nil, &resp); err != nil {
				return err
			}
			if len(resp.Messages) == 0 {
				fmt.Printf("No messages in %s yet.\n", roomName(resp.Room))
				return nil
			}
			fmt.Printf("Recent messages in %s:\n", roomName(resp.Room))
			for _, m := range resp.Messages {
				printChatMessage(m, cfg.Username)
			}
			return nil
		},
	}
	history.Flags().StringVar(&histRoom, "manga-id", "", "room of this manga")

	cmd.AddCommand(join, send, history)
	return cmd
}

// readChat prints what the server sends until the connection ends.
func readChat(c *chatConn, me string) error {
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			return err
		}
		var env models.Envelope
		json.Unmarshal(data, &env)
		switch env.Type {
		case models.ChatJoined:
			var j models.ChatJoinedReply
			json.Unmarshal(data, &j)
			fmt.Printf("--- Now in %s (%d online here) ---\n", roomName(j.Room), len(j.Users))
			for _, m := range j.History {
				printChatMessage(m, me)
			}
		case models.ChatUsers:
			var u models.ChatUsersReply
			json.Unmarshal(data, &u)
			fmt.Printf("Online users (%d):\n", len(u.Users))
			for _, user := range u.Users {
				fmt.Printf("  %s (%s)\n", user.Username, roomName(user.Room))
			}
		case models.ChatHistory:
			var h models.ChatHistoryReply
			json.Unmarshal(data, &h)
			fmt.Printf("Recent messages in %s:\n", roomName(h.Room))
			for _, m := range h.Messages {
				printChatMessage(m, me)
			}
		case models.ChatError:
			var e models.Reply
			json.Unmarshal(data, &e)
			fmt.Println("Error:", e.Message)
		default:
			var m models.ChatMessage
			json.Unmarshal(data, &m)
			printChatMessage(m, me)
		}
	}
}

// chatInput handles one typed line; quit reports /quit.
func chatInput(c *chatConn, line string) (quit bool, err error) {
	if line == "" {
		return false, nil
	}
	if !strings.HasPrefix(line, "/") {
		return false, c.send(models.ChatRequest{Type: models.ChatSend, Message: line})
	}
	cmd, rest, _ := strings.Cut(line, " ")
	rest = strings.TrimSpace(rest)
	switch cmd {
	case "/help":
		fmt.Println(chatHelp)
	case "/quit", "/exit":
		return true, nil
	case "/users":
		return false, c.send(models.ChatRequest{Type: models.ChatUsers})
	case "/history":
		return false, c.send(models.ChatRequest{Type: models.ChatHistory})
	case "/general":
		return false, c.send(models.ChatRequest{Type: models.ChatSwitch, Room: models.GeneralRoom})
	case "/manga":
		if rest == "" {
			return false, errors.New("usage: /manga <manga-id>")
		}
		return false, c.send(models.ChatRequest{Type: models.ChatSwitch, Room: rest})
	case "/pm":
		to, msg, ok := strings.Cut(rest, " ")
		if !ok || strings.TrimSpace(msg) == "" {
			return false, errors.New("usage: /pm <user> <message>")
		}
		return false, c.send(models.ChatRequest{Type: models.ChatPM, To: to, Message: msg})
	default:
		return false, fmt.Errorf("unknown command %s, type /help", cmd)
	}
	return false, nil
}
