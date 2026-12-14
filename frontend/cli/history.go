package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"mangahub/pkg/utils"
)

// historyCmd shows the reading history the web reader records on the server.
func historyCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "history", Short: "Chapters you opened in the web reader"}

	var limit int
	list := &cobra.Command{
		Use:   "list",
		Short: "Show the last chapters you opened, newest first",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			h, err := newAPI(cfg).History(limit)
			if err != nil {
				return err
			}
			if jsonOutput {
				return printJSON(h)
			}
			if len(h.Items) == 0 {
				fmt.Println("No reading history yet. Chapters you open in the web reader appear here.")
				return nil
			}
			tw := newTable()
			fmt.Fprintln(tw, "MANGA\tTITLE\tCHAPTER\tOPENED")
			for _, v := range h.Items {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", v.MangaID, utils.Truncate(v.MangaTitle, 34), v.Chapter, ago(v.ReadAt))
			}
			return tw.Flush()
		},
	}
	list.Flags().IntVar(&limit, "limit", 20, "how many chapters (max 50)")

	clear := &cobra.Command{
		Use:   "clear",
		Short: "Delete your reading history",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			if err := newAPI(cfg).ClearHistory(); err != nil {
				return err
			}
			fmt.Println("Reading history cleared.")
			return nil
		},
	}

	cmd.AddCommand(list, clear)
	return cmd
}
