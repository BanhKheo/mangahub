package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"mangahub/pkg/models"
)

// syncConn is a TCP connection to the sync server.
type syncConn struct {
	conn net.Conn
	r    *bufio.Scanner
}

// dialSync connects and authenticates; it returns the server's welcome.
func dialSync(cfg cliConfig) (*syncConn, models.SyncWelcomeReply, error) {
	var w models.SyncWelcomeReply
	conn, err := net.DialTimeout("tcp", cfg.TCPAddr, 5*time.Second)
	if err != nil {
		return nil, w, withHint(fmt.Errorf("cannot reach the TCP sync server at %s", cfg.TCPAddr),
			"Is the server running? Start it with: mangahub server start")
	}
	c := &syncConn{conn: conn, r: bufio.NewScanner(conn)}
	if err := c.send(models.SyncRequest{Type: models.SyncAuth, Token: cfg.Token, Device: cfg.Device}); err != nil {
		conn.Close()
		return nil, w, err
	}
	typ, line, err := c.next(10 * time.Second)
	if err != nil {
		conn.Close()
		return nil, w, err
	}
	if typ != models.SyncWelcome {
		conn.Close()
		var e models.Reply
		json.Unmarshal(line, &e)
		return nil, w, withHint(errors.New(e.Message), "Log in again: mangahub auth login --username <name>")
	}
	json.Unmarshal(line, &w)
	return c, w, nil
}

func (c *syncConn) send(v any) error {
	data, _ := json.Marshal(v)
	c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := c.conn.Write(append(data, '\n'))
	return err
}

// next reads one line and returns its type; wait 0 means no deadline.
func (c *syncConn) next(wait time.Duration) (string, []byte, error) {
	if wait > 0 {
		c.conn.SetReadDeadline(time.Now().Add(wait))
	} else {
		c.conn.SetReadDeadline(time.Time{})
	}
	if !c.r.Scan() {
		if err := c.r.Err(); err != nil {
			return "", nil, err
		}
		return "", nil, errors.New("connection closed by server")
	}
	var env models.Envelope
	if err := json.Unmarshal(c.r.Bytes(), &env); err != nil {
		return "", nil, fmt.Errorf("bad message from server: %w", err)
	}
	return env.Type, c.r.Bytes(), nil
}
