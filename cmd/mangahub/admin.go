package main

import (
	"fmt"
	"net/url"

	"github.com/spf13/cobra"
)

func adminCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "admin", Short: "Administrator commands (log in as the admin account)"}
	var mangaID string
	release := &cobra.Command{
		Use:     "release",
		Short:   "Release the next chapter: followers get a UDP notification and the chat an announcement",
		Example: "  mangahub admin release --manga-id one-piece",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			var m mangaResp
			if err := newAPI(cfg).do("POST", "/manga/"+url.PathEscape(mangaID)+"/release", nil, &m); err != nil {
				if statusOf(err) == 403 {
					return withHint(err, "Log in as the admin: mangahub auth login --username admin")
				}
				return err
			}
			fmt.Printf("Released %s chapter %s. Subscribers are being notified over UDP.\n", m.Title, number(m.TotalChapters))
			return nil
		},
	}
	release.Flags().StringVar(&mangaID, "manga-id", "", "manga id")
	release.MarkFlagRequired("manga-id")
	cmd.AddCommand(release)
	return cmd
}
