// Command catalog runs the MangaHub Catalog Service: a gRPC server
// (:9092) that owns the manga table in its own SQLite file (catalog.db) and
// imports the seed data in data/ when that file is empty.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"mangahub/backend/catalog"
	"mangahub/backend/config"
	"mangahub/pkg/utils"
)

func main() {
	cfg := config.Load()
	log := utils.NewLogger("catalog")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := catalog.Run(ctx, cfg, log); err != nil {
		log.Error("catalog stopped", "error", err)
		os.Exit(1)
	}
}
