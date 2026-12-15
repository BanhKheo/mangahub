// Command backend runs the MangaHub Gin backend: the HTTP REST API and
// WebSocket chat (:8080), the TCP progress sync (:9090) and the UDP chapter
// notifications (:9091), in one process. It owns the users and libraries
// (mangahub.db) and calls the Catalog Service over gRPC (localhost:9092).
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"mangahub/backend/app"
	"mangahub/backend/config"
	"mangahub/pkg/utils"
)

func main() {
	cfg := config.Load()
	log := utils.NewLogger("backend")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, cfg, log); err != nil {
		log.Error("backend stopped", "error", err)
		os.Exit(1)
	}
}
