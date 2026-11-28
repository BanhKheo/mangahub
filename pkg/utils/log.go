package utils

import (
	"log/slog"
	"os"
	"strings"
)

// NewLogger returns a text logger tagged with the service name. The level
// comes from MANGAHUB_LOG_LEVEL (debug, info, warn, error; default info).
func NewLogger(service string) *slog.Logger {
	var level slog.Level
	if err := level.UnmarshalText([]byte(strings.ToLower(os.Getenv("MANGAHUB_LOG_LEVEL")))); err != nil {
		level = slog.LevelInfo
	}
	h := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})
	return slog.New(h).With("service", service)
}
