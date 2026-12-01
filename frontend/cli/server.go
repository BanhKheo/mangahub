package cli

import (
	"github.com/spf13/cobra"
)

func serverCmd(start *cobra.Command) *cobra.Command {
	cmd := &cobra.Command{Use: "server", Short: "Run or check the MangaHub servers"}
	cmd.AddCommand(start, serverStatusCmd())
	return cmd
}
