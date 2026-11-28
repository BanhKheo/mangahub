package main

import (
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/spf13/cobra"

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
			var e entryResp
			body := map[string]any{"manga_id": mangaID, "status": status, "current_chapter": chapter, "rating": rate}
			if err := newAPI(cfg).do("POST", "/users/library", body, &e); err != nil {
				if statusOf(err) == 409 {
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
			var lib libraryResp
			if err := newAPI(cfg).do("GET", "/users/library?status="+url.QueryEscape(listStatus), nil, &lib); err != nil {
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
			body := map[string]any{"manga_id": upID}
			if cmd.Flags().Changed("status") {
				body["status"] = upStatus
			}
			if cmd.Flags().Changed("chapter") {
				body["current_chapter"] = upChapter
			}
			if cmd.Flags().Changed("rating") {
				body["rating"] = upRating
			}
			if len(body) == 1 {
				return errors.New("give --status, --chapter or --rating")
			}
			e, err := putProgress(body)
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
			if err := newAPI(cfg).do("DELETE", "/users/library/"+url.PathEscape(rmID), nil, nil); err != nil {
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

func printLibrary(items []entryResp, sortBy string) error {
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
	groups := map[string][]entryResp{}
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

func putProgress(body map[string]any) (entryResp, error) {
	var e entryResp
	cfg, err := requireLogin()
	if err != nil {
		return e, err
	}
	err = newAPI(cfg).do("PUT", "/users/progress", body, &e)
	if statusOf(err) == 404 && strings.Contains(err.Error(), "not in your library") {
		return e, withHint(err, "Add it first: mangahub library add --manga-id %s --status reading", body["manga_id"])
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
			var before mangaResp
			if err := newAPI(cfg).do("GET", "/manga/"+url.PathEscape(mangaID), nil, &before); err != nil {
				return err
			}
			if prev := before.MyEntry; prev != nil && chapter < prev.CurrentChapter && !force {
				return withHint(fmt.Errorf("chapter %d is behind your current progress (chapter %d)", chapter, prev.CurrentChapter),
					"Use --force to set backwards progress")
			}
			fmt.Println("Updating reading progress...")
			e, err := putProgress(map[string]any{"manga_id": mangaID, "current_chapter": chapter})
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
