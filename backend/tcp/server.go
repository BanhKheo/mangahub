// Package tcp implements the progress sync server. Clients keep a TCP
// connection open and exchange newline-delimited JSON. Whenever a user's
// progress changes — through HTTP, gRPC or another TCP device — every other
// session of that user receives the update.
package tcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"

	"mangahub/backend/auth"
	"mangahub/backend/config"
	"mangahub/backend/eventstream"
	"mangahub/pkg/grpcclient"
	"mangahub/pkg/models"
)

const DefaultMaxConns = 100

// ProgressSyncServer accepts TCP connections and broadcasts progress updates.
type ProgressSyncServer struct {
	MaxConns  int
	Broadcast chan models.ProgressUpdate // updates waiting to be sent to their user's devices

	core   *grpcclient.Client
	tokens *auth.TokenManager
	log    *slog.Logger

	mu          sync.Mutex
	connections map[string]*client    // by session id
	pending     map[net.Conn]struct{} // accepted connections that have not authenticated yet
	wg          sync.WaitGroup
}

func New(core *grpcclient.Client, tokens *auth.TokenManager, log *slog.Logger) *ProgressSyncServer {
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
	core, err := grpcclient.Dial(cfg.CoreAddr)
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
	go eventstream.Subscribe(ctx, s.core.Events, "tcp-server", s.tokens, s.log, s.onEvent(ctx))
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
