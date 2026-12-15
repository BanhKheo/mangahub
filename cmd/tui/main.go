// Command tui is the MangaHub terminal client (tview). It talks to the
// backend over HTTP (REST), TCP (progress sync), UDP (chapter notices) and
// WebSocket (chat); the backend reaches the catalog over gRPC.
//
//	go run ./cmd/tui -http http://localhost:8080 -tcp localhost:9090 -udp localhost:9091
package main

import (
	"flag"
	"fmt"
	"os"

	"mangahub/frontend/tui"
)

func main() {
	host, _ := os.Hostname()
	cfg := tui.Config{}
	flag.StringVar(&cfg.HTTPURL, "http", env("MANGAHUB_TUI_HTTP", "http://localhost:8080"), "backend HTTP address")
	flag.StringVar(&cfg.TCPAddr, "tcp", env("MANGAHUB_TUI_TCP", "localhost:9090"), "TCP progress sync address")
	flag.StringVar(&cfg.UDPAddr, "udp", env("MANGAHUB_TUI_UDP", "localhost:9091"), "UDP notification address")
	flag.StringVar(&cfg.Device, "device", "tui-"+host, "name of this device, shown to your other sessions")
	flag.Parse()

	if err := tui.New(cfg).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "tui:", err)
		os.Exit(1)
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
