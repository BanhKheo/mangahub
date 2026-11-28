// Command udp-server runs the UDP chapter notification server. It needs
// the gRPC core (MANGAHUB_CORE_ADDR).
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"mangahub/internal/config"
	"mangahub/internal/udp"
	"mangahub/pkg/utils"
)

func main() {
	cfg := config.Load()
	log := utils.NewLogger("udp")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := udp.Run(ctx, cfg, log); err != nil {
		log.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
