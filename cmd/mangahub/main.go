// Command mangahub is the MangaHub command-line client. It talks to every
// server: HTTP for accounts, manga and the library, TCP for progress sync,
// UDP for chapter notifications, WebSocket for chat and gRPC directly. It can
// also start all the servers in one process (mangahub server start).
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

const version = "1.0.0"

// Global flags.
var (
	configPath string
	profile    string
	jsonOutput bool
)

func main() {
	root := &cobra.Command{
		Use:           "mangahub",
		Short:         "MangaHub: track your manga, sync progress and chat",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&configPath, "config", "", "config file (default ~/.mangahub/<profile>.json)")
	root.PersistentFlags().StringVarP(&profile, "profile", "p", envOr("MANGAHUB_PROFILE", "config"),
		"named profile, so two users can share a computer (env MANGAHUB_PROFILE)")
	root.PersistentFlags().BoolVar(&jsonOutput, "json", false, "print raw JSON where supported")

	root.AddCommand(
		initCmd(), configCmd(), authCmd(), mangaCmd(), libraryCmd(), progressCmd(),
		syncCmd(), notifyCmd(), chatCmd(), grpcCmd(), adminCmd(), serverCmd(),
		&cobra.Command{
			Use:   "version",
			Short: "Print the CLI version",
			Run:   func(*cobra.Command, []string) { fmt.Println("mangahub", version) },
		},
	)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		var hint hinted
		if errors.As(err, &hint) {
			fmt.Fprintln(os.Stderr, "  "+hint.hint)
		}
		os.Exit(1)
	}
}

// hinted is an error with a suggestion of what to do next.
type hinted struct {
	err  error
	hint string
}

func (h hinted) Error() string { return h.err.Error() }
func (h hinted) Unwrap() error { return h.err }

func withHint(err error, format string, args ...any) error {
	return hinted{err: err, hint: fmt.Sprintf(format, args...)}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
