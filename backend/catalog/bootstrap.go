package catalog

import (
	"context"
	"fmt"

	"mangahub/pkg/catalogseed"
)

// Bootstrap imports the seed JSON files from dataDir, but only when the
// catalog is empty: once the catalog has data, it is the source of truth and
// chapter updates made at runtime survive restarts.
func (s *Service) Bootstrap(ctx context.Context, dataDir string) error {
	total, err := s.store.Count(ctx)
	if err != nil {
		return fmt.Errorf("count manga: %w", err)
	}
	if total > 0 {
		s.log.Info("manga catalog ready, seed skipped", "total", total)
		return nil
	}
	list, warnings, err := catalogseed.LoadDir(dataDir)
	if err != nil {
		return fmt.Errorf("load manga data: %w", err)
	}
	for _, w := range warnings {
		s.log.Warn("skipped manga entry", "detail", w)
	}
	added, err := s.store.InsertMissing(ctx, list)
	if err != nil {
		return err
	}
	s.log.Info("manga catalog seeded", "dir", dataDir, "loaded", len(list), "added", added)
	return nil
}
