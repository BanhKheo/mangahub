// Command api-server runs the HTTP REST API, the WebSocket chat and the
// web UI. It needs the gRPC core (MANGAHUB_CORE_ADDR).
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"mangahub/backend/config"
	"mangahub/backend/httpserver"
	"mangahub/pkg/utils"
)

func main() {
	cfg := config.Load()
	log := utils.NewLogger("http")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := httpserver.Run(ctx, cfg, log); err != nil {
		log.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
