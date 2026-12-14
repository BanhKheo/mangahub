package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"mangahub/frontend/cli/api"
	"mangahub/pkg/utils"
)

func mangaCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "manga", Short: "Search and view manga"}

	var status, startsWith, sortBy string
	var genres []string
	var limit, page int
	list := func(query string) error {
		return listManga(api.SearchQuery{Query: query, Genres: genres, Status: status, StartsWith: startsWith, Sort: sortBy, Limit: limit}, page)
	}
	search := &cobra.Command{
		Use:     "search <query>",
		Short:   "Search by title or author",
		Example: "  mangahub manga search \"attack on titan\"\n  mangahub manga search romance --genre shoujo --status completed",
		RunE: func(cmd *cobra.Command, args []string) error {
			return list(strings.Join(args, " "))
		},
	}
	browse := &cobra.Command{
		Use:     "list",
		Short:   "Browse the catalog page by page",
		Example: "  mangahub manga list --genre shounen --page 2\n  mangahub manga list --genre action,fantasy --sort updated\n  mangahub manga list --starts-with b",
		RunE: func(cmd *cobra.Command, args []string) error {
			return list("")
		},
	}
	for _, c := range []*cobra.Command{search, browse} {
		c.Flags().StringSliceVar(&genres, "genre", nil, "only titles with every one of these genres, e.g. action,fantasy")
		c.Flags().StringVar(&status, "status", "", "ongoing, completed, hiatus or cancelled")
		c.Flags().StringVar(&startsWith, "starts-with", "", "titles starting with this letter, or # for the rest")
		c.Flags().StringVar(&sortBy, "sort", "title", "title, chapters, updated (latest release) or added")
		c.Flags().IntVar(&limit, "limit", 20, "results per page (max 100)")
		c.Flags().IntVar(&page, "page", 1, "page number")
	}

	info := &cobra.Command{
		Use:     "info <manga-id>",
		Short:   "Show the details of a manga and your progress",
		Example: "  mangahub manga info one-piece",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			m, err := newAPI(cfg).GetManga(args[0])
			if err != nil {
				if api.StatusOf(err) == 404 {
					return withHint(err, "Try searching instead: mangahub manga search \"title\"")
				}
				return err
			}
			if jsonOutput {
				return printJSON(m)
			}
			total := "unknown"
			if m.TotalChapters > 0 {
				total = number(m.TotalChapters)
			}
			fmt.Printf("\n  %s\n  %s\n\n", strings.ToUpper(m.Title), strings.Repeat("=", len(m.Title)))
			fmt.Printf("  ID:       %s\n  Author:   %s\n  Genres:   %s\n  Status:   %s\n  Chapters: %s\n",
				m.ID, m.Author, strings.Join(m.Genres, ", "), statusLabel(m.Status), total)
			if m.CoverURL != "" {
				fmt.Printf("  Cover:    %s\n", m.CoverURL)
			}
			if e := m.MyEntry; e != nil {
				fmt.Printf("\n  Your status: %s\n    Current chapter: %s\n    Rating:          %s\n    Last updated:    %s\n",
					statusLabel(e.Status), chapters(e.CurrentChapter, e.TotalChapters), rating(e.Rating), dateTime(e.UpdatedAt))
			}
			if m.Description != "" {
				fmt.Printf("\n  Description:\n%s\n", wrap(m.Description, 76, "    "))
			}
			fmt.Println("\n  Actions:")
			if m.MyEntry != nil {
				fmt.Printf("    Update progress: mangahub progress update --manga-id %s --chapter %d\n", m.ID, m.MyEntry.CurrentChapter+1)
				fmt.Printf("    Rate:            mangahub library update --manga-id %s --rating 9\n", m.ID)
			} else {
				fmt.Printf("    Add to library:  mangahub library add --manga-id %s --status reading\n", m.ID)
			}
			fmt.Printf("    Discuss:         mangahub chat join --manga-id %s\n\n", m.ID)
			return nil
		},
	}

	var relatedLimit int
	related := &cobra.Command{
		Use:     "related <manga-id>",
		Short:   "Titles that share genres with a manga (not the ones in your library)",
		Example: "  mangahub manga related one-piece",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			resp, err := newAPI(cfg).Related(args[0], relatedLimit)
			if err != nil {
				return err
			}
			if jsonOutput {
				return printJSON(resp)
			}
			if len(resp.Items) == 0 {
				fmt.Println("No related titles found.")
				return nil
			}
			fmt.Printf("\nRelated to %s:\n\n", args[0])
			printMangaTable(resp.Items)
			return nil
		},
	}
	related.Flags().IntVar(&relatedLimit, "limit", 6, "how many titles (max 100)")

	cmd.AddCommand(search, browse, info, related)
	return cmd
}

func listManga(q api.SearchQuery, page int) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	page = max(page, 1)
	limit := q.Limit
	q.Offset = (page - 1) * limit
	if q.Query != "" && !jsonOutput {
		fmt.Printf("Searching for %q...\n", q.Query)
	}
	resp, err := newAPI(cfg).Search(q)
	if err != nil {
		return err
	}
	if jsonOutput {
		return printJSON(resp)
	}
	if resp.Total == 0 {
		fmt.Println("\nNo manga found matching your search criteria.")
		fmt.Println("Suggestions:\n  - Check spelling and try again\n  - Use broader search terms\n  - Browse by genre: mangahub manga list --genre action")
		return nil
	}
	pages := (resp.Total + limit - 1) / limit
	fmt.Printf("\nFound %s (page %d of %d):\n\n", plural(resp.Total, "result"), page, pages)
	printMangaTable(resp.Items)
	if page < pages {
		fmt.Printf("\nMore: add --page %d\n", page+1)
	}
	fmt.Println("\nUse 'mangahub manga info <id>' to view details")
	fmt.Println("Use 'mangahub library add --manga-id <id>' to add to your library")
	return nil
}

func printMangaTable(items []api.Manga) {
	tw := newTable()
	fmt.Fprintln(tw, "ID\tTITLE\tAUTHOR\tSTATUS\tCHAPTERS")
	for _, m := range items {
		total := "?"
		if m.TotalChapters > 0 {
			total = number(m.TotalChapters)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", m.ID, utils.Truncate(m.Title, 34), utils.Truncate(m.Author, 22), statusLabel(m.Status), total)
	}
	tw.Flush()
}

// wrap breaks text into lines of at most width characters, each indented.
func wrap(text string, width int, indent string) string {
	var lines []string
	line := ""
	for _, w := range strings.Fields(text) {
		if line != "" && len(line)+1+len(w) > width {
			lines = append(lines, indent+line)
			line = w
		} else if line == "" {
			line = w
		} else {
			line += " " + w
		}
	}
	if line != "" {
		lines = append(lines, indent+line)
	}
	return strings.Join(lines, "\n")
}
