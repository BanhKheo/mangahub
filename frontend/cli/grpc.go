package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/grpcclient"
	"mangahub/pkg/utils"
)

// grpcCall connects to the Catalog Service and returns a context carrying
// the token.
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
		return withHint(fmt.Errorf("cannot reach the catalog service at %s", cfg.GRPCAddr),
			"Is it running? Start it with: go run ./cmd/catalog")
	}
	return fmt.Errorf("gRPC %s: %s", st.Code(), st.Message())
}

func grpcCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "grpc", Short: "Call the Catalog Service's gRPC API directly"}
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

	cmd.AddCommand(manga)
	return cmd
}
