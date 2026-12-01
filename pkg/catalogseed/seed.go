package catalogseed

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"mangahub/pkg/models"
	"mangahub/pkg/utils"
)

// LoadDir reads every *.json file directly inside dir. Each file holds a JSON
// array of manga. Entries that fail validation are skipped and reported in
// the returned warnings; a later duplicate id is skipped too.
func LoadDir(dir string) (list []models.Manga, warnings []string, err error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, nil, err
	}
	sort.Strings(files)
	seen := map[string]bool{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, nil, err
		}
		var items []models.Manga
		if err := json.Unmarshal(data, &items); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", file, err)
		}
		for i, m := range items {
			m.Status = strings.ToLower(m.Status)
			if err := Validate(m); err != nil {
				warnings = append(warnings, fmt.Sprintf("%s[%d] %q: %v", filepath.Base(file), i, m.ID, err))
				continue
			}
			if seen[m.ID] {
				warnings = append(warnings, fmt.Sprintf("%s[%d]: duplicate id %q", filepath.Base(file), i, m.ID))
				continue
			}
			seen[m.ID] = true
			list = append(list, m)
		}
	}
	return list, warnings, nil
}

// Validate checks the fields every manga needs.
func Validate(m models.Manga) error {
	switch {
	case !utils.ValidID(m.ID):
		return errors.New("id must be lowercase words joined by dashes")
	case strings.TrimSpace(m.Title) == "":
		return errors.New("title is required")
	case !models.ValidMangaStatus(m.Status):
		return fmt.Errorf("unknown status %q", m.Status)
	case m.TotalChapters < 0:
		return errors.New("total_chapters must not be negative")
	}
	return nil
}
