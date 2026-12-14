package cli

import (
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/spf13/cobra"

	"mangahub/frontend/cli/api"
)

const version = "1.0.0"

// Global flags.
var (
	configPath string
	profile    string
	jsonOutput bool
)

// Run executes the CLI with the server launcher supplied by the executable.
func Run(serverStart *cobra.Command) int {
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
		initCmd(), configCmd(), authCmd(), mangaCmd(), libraryCmd(), historyCmd(), progressCmd(),
		syncCmd(), notifyCmd(), chatCmd(), grpcCmd(), adminCmd(), serverCmd(serverStart),
		&cobra.Command{
			Use:   "version",
			Short: "Print the CLI version",
			Run:   func(*cobra.Command, []string) { fmt.Println("mangahub", version) },
		},
	)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		var hint hinted
		var failure *api.HTTPError
		if errors.As(err, &hint) {
			fmt.Fprintln(os.Stderr, "  "+hint.hint)
		} else if errors.Is(err, api.ErrUnavailable) {
			fmt.Fprintln(os.Stderr, "  Is the server running? Start it with: mangahub server start")
		} else if errors.As(err, &failure) && failure.Status == http.StatusUnauthorized && failure.Authenticated {
			fmt.Fprintln(os.Stderr, "  Your session may have expired. Run: mangahub auth login --username <name>")
		}
		return 1
	}
	return 0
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
