// Package tcp implements the progress sync server, part of the Gin backend
// process. Clients keep a TCP connection open and exchange newline-delimited
// JSON (TCP is a byte stream, so the newline frames each message). Whenever
// a user's progress is saved — through HTTP or a TCP message — the user's
// other sessions receive a progress_updated message.
package tcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"

	"mangahub/backend/auth"
	"mangahub/backend/core"
	"mangahub/pkg/models"
)

// Library is the part of the library service the TCP server calls.
// *core.LibraryService implements it in-process and reads the caller from
// ctx (auth.WithClaims).
type Library interface {
	UpdateProgress(ctx context.Context, req core.UpdateProgressRequest) (core.LibraryEntry, error)
}

const DefaultMaxConns = 100

// ProgressSyncServer accepts TCP connections and broadcasts progress updates.
type ProgressSyncServer struct {
	MaxConns  int
	Broadcast chan models.ProgressUpdate // updates waiting to be sent to their user's devices

	library Library
	events  *core.Broker
	tokens  *auth.TokenManager
	log     *slog.Logger

	mu          sync.Mutex
	connections map[string]*client    // by session id
	pending     map[net.Conn]struct{} // accepted connections that have not authenticated yet
	wg          sync.WaitGroup
}

func New(library Library, events *core.Broker, tokens *auth.TokenManager, log *slog.Logger) *ProgressSyncServer {
	return &ProgressSyncServer{
		MaxConns:    DefaultMaxConns,
		Broadcast:   make(chan models.ProgressUpdate, 256),
		library:     library,
		events:      events,
		tokens:      tokens,
		log:         log,
		connections: map[string]*client{},
		pending:     map[net.Conn]struct{}{},
	}
}

// Serve accepts connections on ln until ctx is cancelled, then says bye to
// every client and waits for their handlers to finish.
func (s *ProgressSyncServer) Serve(ctx context.Context, ln net.Listener) error {
	s.log.Info("TCP sync server listening", "addr", ln.Addr().String(), "max_conns", s.MaxConns)
	go s.events.Follow(ctx, "tcp", s.onEvent(ctx))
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
