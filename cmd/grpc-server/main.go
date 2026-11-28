// Command grpc-server runs the MangaHub core: the gRPC services, which own the
// SQLite database and publish the events the other servers react to.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"mangahub/internal/config"
	"mangahub/internal/core"
	"mangahub/pkg/utils"
)

func main() {
	cfg := config.Load()
	log := utils.NewLogger("grpc")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := core.Run(ctx, cfg, log); err != nil {
		log.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
