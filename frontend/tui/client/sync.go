package client

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"mangahub/pkg/models"
)

// Sync is the TCP progress sync connection. Messages are JSON objects, one
// per line: TCP is a byte stream, so the newline is what separates them.
type Sync struct {
	conn    net.Conn
	Welcome models.SyncWelcomeReply

	writeMu sync.Mutex
	once    sync.Once
	done    chan struct{}
}

// DialSync connects, authenticates with the user's token and waits for the
// welcome, which carries this connection's session id.
func DialSync(addr, token, device string) (*Sync, error) {
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		return nil, fmt.Errorf("TCP %s: %w", addr, err)
	}
	s := &Sync{conn: conn, done: make(chan struct{})}
	if err := s.send(models.SyncRequest{Type: models.SyncAuth, Token: token, Device: device}); err != nil {
		conn.Close()
		return nil, err
	}
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("TCP: no welcome: %w", err)
	}
	if err := json.Unmarshal(line, &s.Welcome); err != nil || s.Welcome.Type != models.SyncWelcome {
		var r models.Reply
		json.Unmarshal(line, &r)
		conn.Close()
		return nil, fmt.Errorf("TCP refused: %s", r.Message)
	}
	conn.SetReadDeadline(time.Time{})
	return s, nil
}

func (s *Sync) send(v any) error {
	data, _ := json.Marshal(v)
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	_, err := s.conn.Write(append(data, '\n'))
	return err
}

// Run reads until the connection ends. onUpdate gets the progress another
// session of the same user saved; onEnd gets why the connection ended. Run
// also pings every 30 seconds so the server keeps the connection.
func (s *Sync) Run(onUpdate func(models.ProgressUpdate), onEnd func(error)) {
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-s.done:
				return
			case <-t.C:
				s.send(models.SyncRequest{Type: models.SyncPing})
			}
		}
	}()
	r := bufio.NewScanner(s.conn)
	r.Buffer(make([]byte, 4096), 64*1024)
	var err error
	for r.Scan() {
		var env models.Envelope
		if json.Unmarshal(r.Bytes(), &env) != nil {
			continue
		}
		switch env.Type {
		case models.SyncProgressUpdated:
			var u models.ProgressUpdate
			if json.Unmarshal(r.Bytes(), &u) == nil {
				onUpdate(u)
			}
		case models.SyncBye:
			err = errors.New("the server is shutting down")
		}
	}
	if err == nil {
		err = r.Err()
	}
	if err == nil {
		err = errors.New("connection closed")
	}
	s.Close()
	onEnd(err)
}

// Close ends the connection; Run then returns.
func (s *Sync) Close() {
	s.once.Do(func() {
		close(s.done)
		s.conn.Close()
	})
}

// Closed reports whether Close was called (by the user, e.g. at logout).
func (s *Sync) Closed() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}
