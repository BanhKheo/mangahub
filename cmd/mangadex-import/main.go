// Command mangadex-import downloads popular manga from the public MangaDex
// API (https://api.mangadex.org) and writes them in MangaHub's JSON format,
// skipping series already in the manual data file. The gRPC server loads
// every data/*.json file on start.
//
//	go run ./cmd/mangadex-import -count 100 -out data/mangadex.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"mangahub/pkg/catalogseed"
	"mangahub/pkg/models"
)

func main() {
	count := flag.Int("count", 100, "number of new series to import")
	out := flag.String("out", "data/mangadex.json", "output file")
	existing := flag.String("existing", "data/manga.json", "manual data file; series already there are skipped")
	flag.Parse()

	known := map[string]bool{} // ids and title keys
	if data, err := os.ReadFile(*existing); err == nil {
		var list []models.Manga
		if err := json.Unmarshal(data, &list); err != nil {
			log.Fatalf("read %s: %v", *existing, err)
		}
		for _, m := range list {
			known[m.ID] = true
			known[titleKey(m.Title)] = true
		}
	}

	client := &http.Client{Timeout: 20 * time.Second}
	var result []models.Manga
	for offset := 0; len(result) < *count && offset < 1000; offset += 100 {
		page, err := fetch(client, offset)
		if err != nil {
			log.Fatalf("fetch offset %d: %v", offset, err)
		}
		if len(page.Data) == 0 {
			break
		}
		for _, md := range page.Data {
			m, ok := convert(md)
			if !ok || known[m.ID] || known[titleKey(m.Title)] {
				continue
			}
			if m.TotalChapters == 0 {
				// lastChapter is often blank; count the published chapters instead.
				m.TotalChapters = lastChapter(client, md.ID)
				time.Sleep(250 * time.Millisecond)
			}
			if err := catalogseed.Validate(m); err != nil {
				log.Printf("skip %q: %v", m.Title, err)
				continue
			}
			known[m.ID], known[titleKey(m.Title)] = true, true
			result = append(result, m)
			if len(result) == *count {
				break
			}
		}
		log.Printf("offset %d: %d series collected", offset, len(result))
		time.Sleep(500 * time.Millisecond) // MangaDex allows about 5 requests per second
	}

	data, _ := json.MarshalIndent(result, "", "  ")
	if err := os.WriteFile(*out, append(data, '\n'), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Wrote %d series to %s\n", len(result), *out)
}
