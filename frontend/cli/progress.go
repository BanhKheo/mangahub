package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"mangahub/frontend/cli/api"
)

func putProgress(progress api.Progress) (api.Entry, error) {
	cfg, err := requireLogin()
	if err != nil {
		return api.Entry{}, err
	}
	e, err := newAPI(cfg).Update(progress)
	if api.StatusOf(err) == 404 && strings.Contains(err.Error(), "not in your library") {
		return e, withHint(err, "Add it first: mangahub library add --manga-id %s --status reading", progress.MangaID)
	}
	return e, err
}

func progressCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "progress", Short: "Track your reading progress"}
	var mangaID string
	var chapter int32
	var force bool
	update := &cobra.Command{
		Use:     "update",
		Short:   "Set the chapter you are at; your other devices get the update over TCP",
		Example: "  mangahub progress update --manga-id one-piece --chapter 1095",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			before, err := newAPI(cfg).GetManga(mangaID)
			if err != nil {
				return err
			}
			if prev := before.MyEntry; prev != nil && chapter < prev.CurrentChapter && !force {
				return withHint(fmt.Errorf("chapter %d is behind your current progress (chapter %d)", chapter, prev.CurrentChapter),
					"Use --force to set backwards progress")
			}
			fmt.Println("Updating reading progress...")
			e, err := putProgress(api.Progress{MangaID: mangaID, Chapter: &chapter})
			if err != nil {
				return fmt.Errorf("progress update failed: %w", err)
			}
			fmt.Printf("\nProgress updated successfully!\n  Manga:   %s\n", e.MangaTitle)
			if prev := before.MyEntry; prev != nil {
				fmt.Printf("  Previous: chapter %s\n", number(prev.CurrentChapter))
			}
			fmt.Printf("  Current:  chapter %s\n  Status:   %s\n  Updated:  %s\n", chapters(e.CurrentChapter, e.TotalChapters), statusLabel(e.Status), dateTime(e.UpdatedAt))
			fmt.Println("\nDevices connected with 'mangahub sync connect' receive this update over TCP.")
			return nil
		},
	}
	update.Flags().StringVar(&mangaID, "manga-id", "", "manga id")
	update.Flags().Int32Var(&chapter, "chapter", 0, "chapter number")
	update.Flags().BoolVar(&force, "force", false, "allow going back to an earlier chapter")
	update.MarkFlagRequired("manga-id")
	update.MarkFlagRequired("chapter")
	cmd.AddCommand(update)
	return cmd
}
