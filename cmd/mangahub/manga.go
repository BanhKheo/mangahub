package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"mangahub/pkg/utils"
)

func mangaCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "manga", Short: "Search and view manga"}

	var genre, status string
	var limit, page int
	search := &cobra.Command{
		Use:     "search <query>",
		Short:   "Search by title or author",
		Example: "  mangahub manga search \"attack on titan\"\n  mangahub manga search romance --genre shoujo --status completed",
		RunE: func(cmd *cobra.Command, args []string) error {
			return listManga(strings.Join(args, " "), genre, status, limit, page)
		},
	}
	list := &cobra.Command{
		Use:     "list",
		Short:   "Browse the catalog page by page",
		Example: "  mangahub manga list --genre shounen --page 2",
		RunE: func(cmd *cobra.Command, args []string) error {
			return listManga("", genre, status, limit, page)
		},
	}
	for _, c := range []*cobra.Command{search, list} {
		c.Flags().StringVar(&genre, "genre", "", "only this genre, e.g. action, shounen, romance")
		c.Flags().StringVar(&status, "status", "", "ongoing, completed, hiatus or cancelled")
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
			var m mangaResp
			if err := newAPI(cfg).do("GET", "/manga/"+url.PathEscape(args[0]), nil, &m); err != nil {
				if statusOf(err) == 404 {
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

	cmd.AddCommand(search, list, info)
	return cmd
}

func listManga(query, genre, status string, limit, page int) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	page = max(page, 1)
	q := url.Values{}
	q.Set("q", query)
	q.Set("genre", genre)
	q.Set("status", status)
	q.Set("limit", strconv.Itoa(limit))
	q.Set("offset", strconv.Itoa((page-1)*limit))
	var resp searchResp
	if query != "" && !jsonOutput {
		fmt.Printf("Searching for %q...\n", query)
	}
	if err := newAPI(cfg).do("GET", "/manga?"+q.Encode(), nil, &resp); err != nil {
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
	tw := newTable()
	fmt.Fprintln(tw, "ID\tTITLE\tAUTHOR\tSTATUS\tCHAPTERS")
	for _, m := range resp.Items {
		total := "?"
		if m.TotalChapters > 0 {
			total = number(m.TotalChapters)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", m.ID, utils.Truncate(m.Title, 34), utils.Truncate(m.Author, 22), statusLabel(m.Status), total)
	}
	tw.Flush()
	if page < pages {
		fmt.Printf("\nMore: add --page %d\n", page+1)
	}
	fmt.Println("\nUse 'mangahub manga info <id>' to view details")
	fmt.Println("Use 'mangahub library add --manga-id <id>' to add to your library")
	return nil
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
