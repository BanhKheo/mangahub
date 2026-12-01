package catalogseed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The data files shipped with the project must load without warnings and
// cover the major demographics (15+ series each, as the spec asks).
func TestProjectDataFiles(t *testing.T) {
	list, warnings, err := LoadDir(filepath.Join("..", "..", "data"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range warnings {
		t.Error(w)
	}
	if len(list) < 100 {
		t.Errorf("only %d manga in data/", len(list))
	}
	count := map[string]int{}
	for _, m := range list {
		for _, g := range m.Genres {
			count[strings.ToLower(g)]++
		}
	}
	for _, demo := range []string{"shounen", "shoujo", "seinen", "josei"} {
		if count[demo] < 15 {
			t.Errorf("%s: %d series, want at least 15", demo, count[demo])
		}
	}
}

func TestLoadDirSkipsBadEntries(t *testing.T) {
	dir := t.TempDir()
	data := `[
	  {"id": "good-one", "title": "Good", "status": "ongoing", "genres": []},
	  {"id": "Bad Id", "title": "Bad", "status": "ongoing"},
	  {"id": "no-status", "title": "No status", "status": "unknown"},
	  {"id": "good-one", "title": "Duplicate", "status": "completed"}
	]`
	if err := os.WriteFile(filepath.Join(dir, "a.json"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	list, warnings, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != "good-one" || list[0].Title != "Good" {
		t.Errorf("loaded %+v", list)
	}
	if len(warnings) != 3 {
		t.Errorf("warnings: %v", warnings)
	}

	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadDir(dir); err == nil {
		t.Error("broken JSON file accepted")
	}
}
