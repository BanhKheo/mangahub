package cli

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"mangahub/frontend/cli/api"
	"mangahub/pkg/models"
	"mangahub/pkg/utils"
)

func libraryCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "library", Short: "Manage your reading list"}

	var mangaID, status string
	var chapter, rate int32
	add := &cobra.Command{
		Use:     "add",
		Short:   "Add a manga to your library",
		Example: "  mangahub library add --manga-id one-piece --status reading\n  mangahub library add --manga-id death-note --status completed --rating 9",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			e, err := newAPI(cfg).Add(mangaID, status, chapter, rate)
			if err != nil {
				if api.StatusOf(err) == 409 {
					return withHint(err, "Try: mangahub library update --manga-id %s --status <status>", mangaID)
				}
				return err
			}
			fmt.Printf("Added %s to your library as %s (chapter %s).\n", e.MangaTitle, statusLabel(e.Status), chapters(e.CurrentChapter, e.TotalChapters))
			return nil
		},
	}
	add.Flags().StringVar(&mangaID, "manga-id", "", "manga id, see 'mangahub manga search'")
	add.Flags().StringVar(&status, "status", "", "reading, completed, plan-to-read, on-hold or dropped (default plan-to-read)")
	add.Flags().Int32Var(&chapter, "chapter", 0, "chapter you are at")
	add.Flags().Int32Var(&rate, "rating", 0, "your rating, 1-10")
	add.MarkFlagRequired("manga-id")

	var listStatus, sortBy string
	list := &cobra.Command{
		Use:     "list",
		Short:   "Show your library grouped by status",
		Example: "  mangahub library list\n  mangahub library list --status reading --sort-by title",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			lib, err := newAPI(cfg).Library(listStatus)
			if err != nil {
				return err
			}
			if jsonOutput {
				return printJSON(lib)
			}
			return printLibrary(lib.Items, sortBy)
		},
	}
	list.Flags().StringVar(&listStatus, "status", "", "only this status")
	list.Flags().StringVar(&sortBy, "sort-by", "last-updated", "last-updated or title")

	var upID, upStatus string
	var upChapter, upRating int32
	update := &cobra.Command{
		Use:     "update",
		Short:   "Change status, chapter or rating of a library entry",
		Example: "  mangahub library update --manga-id one-piece --status completed --rating 10",
		RunE: func(cmd *cobra.Command, args []string) error {
			progress := api.Progress{MangaID: upID}
			if cmd.Flags().Changed("status") {
				progress.Status = &upStatus
			}
			if cmd.Flags().Changed("chapter") {
				progress.Chapter = &upChapter
			}
			if cmd.Flags().Changed("rating") {
				progress.Rating = &upRating
			}
			if progress.Chapter == nil && progress.Status == nil && progress.Rating == nil {
				return errors.New("give --status, --chapter or --rating")
			}
			e, err := putProgress(progress)
			if err != nil {
				return err
			}
			fmt.Printf("Updated %s: %s, chapter %s, rating %s.\n", e.MangaTitle, statusLabel(e.Status), chapters(e.CurrentChapter, e.TotalChapters), rating(e.Rating))
			return nil
		},
	}
	update.Flags().StringVar(&upID, "manga-id", "", "manga id")
	update.Flags().StringVar(&upStatus, "status", "", "new status")
	update.Flags().Int32Var(&upChapter, "chapter", 0, "current chapter")
	update.Flags().Int32Var(&upRating, "rating", 0, "rating 1-10, 0 removes it")
	update.MarkFlagRequired("manga-id")

	var rmID string
	remove := &cobra.Command{
		Use:   "remove",
		Short: "Remove a manga from your library",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			if err := newAPI(cfg).Remove(rmID); err != nil {
				return err
			}
			fmt.Printf("Removed %s from your library.\n", rmID)
			return nil
		},
	}
	remove.Flags().StringVar(&rmID, "manga-id", "", "manga id")
	remove.MarkFlagRequired("manga-id")

	cmd.AddCommand(add, list, update, remove)
	return cmd
}

func printLibrary(items []api.Entry, sortBy string) error {
	if len(items) == 0 {
		fmt.Println("Your library is empty.\n\nGet started by searching and adding manga:")
		fmt.Println("  mangahub manga search \"your favorite series\"\n  mangahub library add --manga-id <id> --status reading")
		return nil
	}
	if sortBy == "title" {
		sort.SliceStable(items, func(i, j int) bool {
			return strings.ToLower(items[i].MangaTitle) < strings.ToLower(items[j].MangaTitle)
		})
	}
	groups := map[string][]api.Entry{}
	for _, e := range items {
		groups[e.Status] = append(groups[e.Status], e)
	}
	fmt.Printf("Your Manga Library (%d entries)\n", len(items))
	for _, st := range models.LibraryStatuses {
		group := groups[st]
		if len(group) == 0 {
			continue
		}
		fmt.Printf("\n%s (%d):\n", statusLabel(st), len(group))
		tw := newTable()
		fmt.Fprintln(tw, "  ID\tTITLE\tCHAPTER\tRATING\tUPDATED")
		for _, e := range group {
			fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\t%s\n", e.MangaID, utils.Truncate(e.MangaTitle, 34),
				chapters(e.CurrentChapter, e.TotalChapters), rating(e.Rating), ago(e.UpdatedAt))
		}
		tw.Flush()
	}
	return nil
}
