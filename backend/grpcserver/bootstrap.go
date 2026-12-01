package grpcserver

import (
	"context"
	"fmt"

	"mangahub/backend/auth"
	"mangahub/pkg/catalogseed"
)

// Bootstrap loads the manga seed files from dataDir and creates the admin
// account if it does not exist.
func (s *Service) Bootstrap(ctx context.Context, dataDir, adminUser, adminPass string) error {
	list, warnings, err := catalogseed.LoadDir(dataDir)
	if err != nil {
		return fmt.Errorf("load manga data: %w", err)
	}
	for _, w := range warnings {
		s.log.Warn("skipped manga entry", "detail", w)
	}
	added, err := s.manga.InsertMissing(ctx, list)
	if err != nil {
		return err
	}
	total, _ := s.manga.Count(ctx)
	s.log.Info("manga catalog ready", "dir", dataDir, "loaded", len(list), "added", added, "total", total)

	hash, err := auth.HashPassword(adminPass)
	if err != nil {
		return err
	}
	created, err := s.accounts.EnsureAdmin(ctx, adminUser, hash)
	if err != nil {
		return fmt.Errorf("create admin: %w", err)
	}
	if created {
		s.log.Info("admin account created", "username", adminUser)
	}
	return nil
}
