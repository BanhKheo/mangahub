package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/frontend/cli/api"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/grpcclient"
	"mangahub/pkg/utils"
)

// grpcCall connects to the core and returns a context carrying the token.
func grpcCall(cfg cliConfig) (*grpcclient.Client, context.Context, context.CancelFunc, error) {
	client, err := grpcclient.Dial(cfg.GRPCAddr)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if cfg.Token != "" {
		ctx = grpcclient.WithToken(ctx, cfg.Token)
	}
	return client, ctx, func() { cancel(); client.Close() }, nil
}

// grpcError makes gRPC errors readable.
func grpcError(cfg cliConfig, err error) error {
	st := status.Convert(err)
	if st.Code() == codes.Unavailable || st.Code() == codes.DeadlineExceeded {
		return withHint(fmt.Errorf("cannot reach the gRPC service at %s", cfg.GRPCAddr),
			"Is the server running? Start it with: mangahub server start")
	}
	return fmt.Errorf("gRPC %s: %s", st.Code(), st.Message())
}

func grpcCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "grpc", Short: "Call the gRPC services directly"}
	manga := &cobra.Command{Use: "manga", Short: "MangaService calls"}

	var id string
	get := &cobra.Command{
		Use:     "get",
		Short:   "MangaService.GetManga",
		Example: "  mangahub grpc manga get --id one-piece",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			client, ctx, done, err := grpcCall(cfg)
			if err != nil {
				return err
			}
			defer done()
			start := time.Now()
			m, err := client.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: id})
			if err != nil {
				return grpcError(cfg, err)
			}
			if jsonOutput {
				return printJSON(m)
			}
			fmt.Printf("GetManga via gRPC (%s, %s)\n", cfg.GRPCAddr, time.Since(start).Round(time.Microsecond))
			fmt.Printf("  id:             %s\n  title:          %s\n  author:         %s\n  genres:         %s\n  status:         %s\n  total_chapters: %d\n  description:    %s\n",
				m.Id, m.Title, m.Author, strings.Join(m.Genres, ", "), m.Status, m.TotalChapters, utils.Truncate(m.Description, 100))
			return nil
		},
	}
	get.Flags().StringVar(&id, "id", "", "manga id")
	get.MarkFlagRequired("id")

	var query, genre, mangaStatus string
	var limit int32
	search := &cobra.Command{
		Use:     "search",
		Short:   "MangaService.SearchManga",
		Example: "  mangahub grpc manga search --query naruto",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			client, ctx, done, err := grpcCall(cfg)
			if err != nil {
				return err
			}
			defer done()
			start := time.Now()
			resp, err := client.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Query: query, Genre: genre, Status: mangaStatus, Limit: limit})
			if err != nil {
				return grpcError(cfg, err)
			}
			if jsonOutput {
				return printJSON(resp)
			}
			fmt.Printf("SearchManga via gRPC: %d results (%s)\n\n", resp.Total, time.Since(start).Round(time.Microsecond))
			tw := newTable()
			fmt.Fprintln(tw, "ID\tTITLE\tSTATUS\tCHAPTERS")
			for _, m := range resp.Items {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%d\n", m.Id, utils.Truncate(m.Title, 40), m.Status, m.TotalChapters)
			}
			return tw.Flush()
		},
	}
	search.Flags().StringVar(&query, "query", "", "title, author or id")
	search.Flags().StringVar(&genre, "genre", "", "genre filter")
	search.Flags().StringVar(&mangaStatus, "status", "", "status filter")
	search.Flags().Int32Var(&limit, "limit", 20, "maximum results")
	manga.AddCommand(get, search)

	progress := &cobra.Command{Use: "progress", Short: "LibraryService progress calls"}
	var mangaID, newStatus string
	var chapter int32
	update := &cobra.Command{
		Use:     "update",
		Short:   "LibraryService.UpdateProgress",
		Example: "  mangahub grpc progress update --manga-id one-piece --chapter 1097",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			req := &pb.UpdateProgressRequest{MangaId: mangaID, Source: "grpc:cli"}
			if cmd.Flags().Changed("chapter") {
				req.CurrentChapter = &chapter
			}
			if cmd.Flags().Changed("status") {
				req.Status = &newStatus
			}
			if req.CurrentChapter == nil && req.Status == nil {
				return errors.New("give --chapter or --status")
			}
			client, ctx, done, err := grpcCall(cfg)
			if err != nil {
				return err
			}
			defer done()
			e, err := client.Library.UpdateProgress(ctx, req)
			if err != nil {
				return grpcError(cfg, err)
			}
			fmt.Printf("UpdateProgress via gRPC: %s is at chapter %s (%s). The core broadcast it to your TCP devices.\n",
				e.MangaTitle, chapters(e.CurrentChapter, e.TotalChapters), statusLabel(e.Status))
			return nil
		},
	}
	update.Flags().StringVar(&mangaID, "manga-id", "", "manga id")
	update.Flags().Int32Var(&chapter, "chapter", 0, "chapter number")
	update.Flags().StringVar(&newStatus, "status", "", "new status")
	update.MarkFlagRequired("manga-id")
	progress.AddCommand(update)

	library := &cobra.Command{Use: "library", Short: "LibraryService calls"}
	library.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "LibraryService.GetLibrary",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			client, ctx, done, err := grpcCall(cfg)
			if err != nil {
				return err
			}
			defer done()
			resp, err := client.Library.GetLibrary(ctx, &pb.GetLibraryRequest{})
			if err != nil {
				return grpcError(cfg, err)
			}
			if jsonOutput {
				return printJSON(resp)
			}
			items := make([]api.Entry, 0, len(resp.Items))
			for _, e := range resp.Items {
				items = append(items, api.Entry{MangaID: e.MangaId, MangaTitle: e.MangaTitle, Status: e.Status,
					CurrentChapter: e.CurrentChapter, TotalChapters: e.TotalChapters, Rating: e.Rating, UpdatedAt: e.UpdatedAtUnix})
			}
			return printLibrary(items, "")
		},
	})

	cmd.AddCommand(manga, progress, library)
	return cmd
}
