package tcp

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mangahub/backend/auth"
	"mangahub/pkg/models"
	"mangahub/pkg/utils"
)

const (
	authTimeout = 10 * time.Second
	// Clients ping every 30 seconds; a connection silent for longer than
	// idleTimeout is considered dead.
	idleTimeout  = 90 * time.Second
	writeTimeout = 5 * time.Second
	maxLineBytes = 16 * 1024
	sendBuffer   = 32
)

// errNoAuth means the connection ended or timed out before an auth message.
var errNoAuth = errors.New("expected an auth message")

// client is one authenticated connection.
type client struct {
	sessionID   string
	conn        net.Conn
	userID      int64
	username    string
	device      string
	claims      *auth.Claims // verified once at auth; checked for expiry on each change
	connectedAt time.Time
	sent        atomic.Int64
	received    atomic.Int64

	sendMu sync.Mutex
	send   chan []byte // lines waiting for writeLoop
	closed bool
}

// handle runs one connection: authentication, then the request loop.
func (s *ProgressSyncServer) handle(ctx context.Context, conn net.Conn) {
	remote := conn.RemoteAddr().String()
	reader := bufio.NewScanner(conn)
	reader.Buffer(make([]byte, 4096), maxLineBytes)

	c, err := s.authenticate(conn, reader)
	if err != nil {
		s.mu.Lock()
		delete(s.pending, conn)
		s.mu.Unlock()
		switch {
		case ctx.Err() != nil:
		case errors.Is(err, errNoAuth):
			s.log.Debug("TCP client left before authenticating", "remote", remote) // e.g. a health check
		default:
			s.log.Warn("TCP authentication failed", "remote", remote, "error", err)
			writeLine(conn, models.Reply{Type: models.SyncError, Message: err.Error()})
		}
		conn.Close()
		return
	}

	// The welcome is queued before the client becomes visible to broadcasts,
	// so it is always the first line the client reads.
	s.mu.Lock()
	delete(s.pending, conn)
	s.connections[c.sessionID] = c
	devices := s.devicesLocked(c)
	c.enqueue(mustJSON(models.SyncWelcomeReply{
		Type: models.SyncWelcome, SessionID: c.sessionID, UserID: c.userID,
		Username: c.username, Device: c.device, Devices: devices,
	}))
	if ctx.Err() != nil {
		c.close() // shutdown began while this client was authenticating
	}
	s.mu.Unlock()

	log := s.log.With("session", c.sessionID, "user", c.username, "device", c.device)
	log.Info("TCP client connected", "remote", remote, "devices", devices)
	go c.writeLoop(log)

	for {
		conn.SetReadDeadline(time.Now().Add(idleTimeout))
		if !reader.Scan() {
			break
		}
		c.received.Add(1)
		s.dispatch(ctx, c, reader.Bytes(), log)
	}
	if err := reader.Err(); err != nil && !isClosed(err) {
		log.Info("TCP read ended", "error", err)
	}

	s.mu.Lock()
	delete(s.connections, c.sessionID)
	s.mu.Unlock()
	c.close()
	log.Info("TCP client disconnected", "sent", c.sent.Load(), "received", c.received.Load())
}

// authenticate waits for an auth message with a valid token. Pings are
// answered meanwhile so health checks work without a token.
func (s *ProgressSyncServer) authenticate(conn net.Conn, reader *bufio.Scanner) (*client, error) {
	conn.SetReadDeadline(time.Now().Add(authTimeout))
	var req models.SyncRequest
	for {
		if !reader.Scan() {
			if err := reader.Err(); err != nil && !isClosed(err) {
				return nil, errors.New("timed out waiting for the auth message")
			}
			return nil, errNoAuth
		}
		req = models.SyncRequest{}
		if err := json.Unmarshal(reader.Bytes(), &req); err != nil || (req.Type != models.SyncAuth && req.Type != models.SyncPing) {
			return nil, errors.New(`first message must be {"type":"auth","token":"..."}`)
		}
		if req.Type == models.SyncAuth {
			break
		}
		writeLine(conn, models.Reply{Type: models.SyncPong})
	}
	claims, err := s.tokens.Verify(req.Token)
	if err != nil || claims.UserID <= 0 {
		return nil, errors.New("authentication failed: invalid or expired token")
	}
	device := utils.Truncate(strings.TrimSpace(req.Device), 30)
	if device == "" {
		device = "device"
	}
	return &client{
		sessionID:   newSessionID(),
		conn:        conn,
		userID:      claims.UserID,
		username:    claims.Username,
		device:      device,
		claims:      claims,
		connectedAt: time.Now(),
		send:        make(chan []byte, sendBuffer),
	}, nil
}

// enqueue hands a line to the writer without blocking. A client that does
// not read fast enough is disconnected rather than slowing everyone down.
func (c *client) enqueue(data []byte) {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if c.closed {
		return
	}
	select {
	case c.send <- data:
	default:
		c.closed = true
		close(c.send)
	}
}

func (c *client) writeLoop(log *slog.Logger) {
	for data := range c.send {
		// data is shared by every client of a broadcast: appending the
		// newline to it would write into the same array from many goroutines.
		line := make([]byte, len(data)+1)
		copy(line, data)
		line[len(data)] = '\n'
		c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		if _, err := c.conn.Write(line); err != nil {
			if !isClosed(err) {
				log.Warn("TCP send failed", "error", err)
			}
			c.conn.Close()
			for range c.send { // drain until close() closes the channel
			}
			return
		}
		c.sent.Add(1)
	}
	c.conn.Close()
}

// close stops the writer after it flushes what is queued; the writer then
// closes the connection, which ends the read loop.
func (c *client) close() {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.send)
	}
}

func writeLine(conn net.Conn, v any) {
	conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	conn.Write(append(mustJSON(v), '\n'))
}

func mustJSON(v any) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}

func newSessionID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return "sess_" + hex.EncodeToString(b)
}

func isClosed(err error) bool {
	return errors.Is(err, net.ErrClosed)
}
