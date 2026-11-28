// Package tcp implements the progress sync server. Clients keep a TCP
// connection open and exchange newline-delimited JSON. Whenever a user's
// progress changes — through HTTP, gRPC or another TCP device — every device
// of that user receives the update.
package tcp

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc/status"

	pb "mangahub/gen/mangahubpb"
	"mangahub/internal/auth"
	"mangahub/internal/config"
	"mangahub/internal/coreclient"
	"mangahub/pkg/models"
	"mangahub/pkg/utils"
)

const (
	DefaultMaxConns = 100
	authTimeout     = 10 * time.Second
	// Clients ping every 30 seconds; a connection silent for longer than
	// idleTimeout is considered dead.
	idleTimeout  = 90 * time.Second
	writeTimeout = 5 * time.Second
	maxLineBytes = 16 * 1024
	sendBuffer   = 32
)

// errNoAuth means the connection ended or timed out before an auth message.
var errNoAuth = errors.New("expected an auth message")

// ProgressSyncServer accepts TCP connections and broadcasts progress updates.
type ProgressSyncServer struct {
	MaxConns  int
	Broadcast chan models.ProgressUpdate // updates waiting to be sent to their user's devices

	core   *coreclient.Client
	tokens *auth.TokenManager
	log    *slog.Logger

	mu          sync.Mutex
	connections map[string]*client    // by session id
	pending     map[net.Conn]struct{} // accepted connections that have not authenticated yet
	wg          sync.WaitGroup
}

// client is one authenticated connection.
type client struct {
	sessionID   string
	conn        net.Conn
	userID      int64
	username    string
	device      string
	token       string
	connectedAt time.Time
	sent        atomic.Int64
	received    atomic.Int64

	sendMu sync.Mutex
	send   chan []byte // lines waiting for writeLoop
	closed bool
}

func New(core *coreclient.Client, tokens *auth.TokenManager, log *slog.Logger) *ProgressSyncServer {
	return &ProgressSyncServer{
		MaxConns:    DefaultMaxConns,
		Broadcast:   make(chan models.ProgressUpdate, 256),
		core:        core,
		tokens:      tokens,
		log:         log,
		connections: map[string]*client{},
		pending:     map[net.Conn]struct{}{},
	}
}

// Run connects to the core and serves on cfg.TCPAddr until ctx is cancelled.
func Run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	core, err := coreclient.Dial(cfg.CoreAddr)
	if err != nil {
		return err
	}
	defer core.Close()
	ln, err := net.Listen("tcp", cfg.TCPAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.TCPAddr, err)
	}
	return New(core, auth.NewTokenManager(cfg.JWTSecret, auth.TokenTTL), log).Serve(ctx, ln)
}

// Serve accepts connections on ln until ctx is cancelled, then says bye to
// every client and waits for their handlers to finish.
func (s *ProgressSyncServer) Serve(ctx context.Context, ln net.Listener) error {
	s.log.Info("TCP sync server listening", "addr", ln.Addr().String(), "max_conns", s.MaxConns)
	go s.core.Subscribe(ctx, "tcp-server", s.tokens, s.log, s.onEvent(ctx))
	go s.broadcastLoop(ctx)
	go func() {
		<-ctx.Done()
		ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return fmt.Errorf("accept: %w", err)
		}
		if !s.reserve(conn) {
			s.log.Warn("connection rejected, server at capacity", "remote", conn.RemoteAddr().String())
			writeLine(conn, models.Reply{Type: models.SyncError, Message: "server at capacity, try again later"})
			conn.Close()
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handle(ctx, conn)
		}()
	}

	s.log.Info("shutting down TCP sync server")
	s.mu.Lock()
	for _, c := range s.connections {
		c.enqueue(mustJSON(models.Reply{Type: models.SyncBye, Message: "server shutting down"}))
		c.close()
	}
	for conn := range s.pending {
		conn.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
	return nil
}

// reserve counts a new connection against MaxConns.
func (s *ProgressSyncServer) reserve(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.connections)+len(s.pending) >= s.MaxConns {
		return false
	}
	s.pending[conn] = struct{}{}
	return true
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
		token:       req.Token,
		connectedAt: time.Now(),
		send:        make(chan []byte, sendBuffer),
	}, nil
}

func (s *ProgressSyncServer) dispatch(ctx context.Context, c *client, line []byte, log *slog.Logger) {
	var req models.SyncRequest
	if err := json.Unmarshal(line, &req); err != nil {
		c.enqueue(mustJSON(models.Reply{Type: models.SyncError, Message: "invalid JSON"}))
		return
	}
	switch req.Type {
	case models.SyncPing:
		c.enqueue(mustJSON(models.Reply{Type: models.SyncPong}))
	case models.SyncStatus:
		s.mu.Lock()
		devices := s.devicesLocked(c)
		s.mu.Unlock()
		c.enqueue(mustJSON(models.SyncStatusReply{
			Type: models.SyncStatus, SessionID: c.sessionID, Device: c.device, Devices: devices,
			ConnectedAt: c.connectedAt.Unix(), Sent: c.sent.Load(), Received: c.received.Load(),
		}))
	case models.SyncProgress:
		s.updateProgress(ctx, c, req, log)
	default:
		c.enqueue(mustJSON(models.Reply{Type: models.SyncError, Message: fmt.Sprintf("unknown message type %q", req.Type)}))
	}
}

// updateProgress sends a device's progress to the core. The resulting event
// comes back through the event stream and reaches all of the user's devices,
// this one included, which is the confirmation.
func (s *ProgressSyncServer) updateProgress(ctx context.Context, c *client, req models.SyncRequest, log *slog.Logger) {
	if req.MangaID == "" || req.Chapter == nil {
		c.enqueue(mustJSON(models.Reply{Type: models.SyncError, Message: "progress needs manga_id and chapter"}))
		return
	}
	update := &pb.UpdateProgressRequest{MangaId: req.MangaID, CurrentChapter: req.Chapter, Source: "tcp:" + c.device}
	if req.Status != "" {
		update.Status = &req.Status
	}
	callCtx, cancel := context.WithTimeout(coreclient.WithToken(ctx, c.token), 5*time.Second)
	defer cancel()
	if _, err := s.core.Library.UpdateProgress(callCtx, update); err != nil {
		log.Warn("progress update rejected", "manga_id", req.MangaID, "error", err)
		c.enqueue(mustJSON(models.Reply{Type: models.SyncError, Message: status.Convert(err).Message()}))
	}
}

// onEvent turns core events into progress updates for Broadcast.
func (s *ProgressSyncServer) onEvent(ctx context.Context) func(*pb.Event) {
	return func(e *pb.Event) {
		p := e.GetProgress()
		if p == nil || p.GetEntry() == nil {
			return
		}
		update := models.ProgressUpdate{
			Type:          models.SyncProgress,
			UserID:        p.GetUserId(),
			Username:      p.GetUsername(),
			MangaID:       p.GetEntry().GetMangaId(),
			MangaTitle:    p.GetEntry().GetMangaTitle(),
			Chapter:       p.GetEntry().GetCurrentChapter(),
			TotalChapters: p.GetEntry().GetTotalChapters(),
			Status:        p.GetEntry().GetStatus(),
			Source:        p.GetSource(),
			Timestamp:     e.GetAtUnix(),
		}
		select {
		case s.Broadcast <- update:
		case <-ctx.Done():
		}
	}
}

// broadcastLoop sends each update to every connection of its user.
func (s *ProgressSyncServer) broadcastLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case u := <-s.Broadcast:
			data := mustJSON(u)
			s.mu.Lock()
			n := 0
			for _, c := range s.connections {
				if c.userID == u.UserID {
					c.enqueue(data)
					n++
				}
			}
			s.mu.Unlock()
			s.log.Info("progress broadcast", "user", u.Username, "manga_id", u.MangaID, "chapter", u.Chapter,
				"source", u.Source, "devices", n)
		}
	}
}

// Connections returns how many authenticated clients are connected.
func (s *ProgressSyncServer) Connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.connections)
}

func (s *ProgressSyncServer) devicesLocked(c *client) int {
	n := 0
	for _, other := range s.connections {
		if other.userID == c.userID {
			n++
		}
	}
	return n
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
		c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		if _, err := c.conn.Write(append(data, '\n')); err != nil {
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
