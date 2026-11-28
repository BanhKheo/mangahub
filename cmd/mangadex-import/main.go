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
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"mangahub/internal/manga"
	"mangahub/pkg/models"
	"mangahub/pkg/utils"
)

const (
	apiBase   = "https://api.mangadex.org"
	userAgent = "MangaHub-Student-Project/1.0 (IT096IU course project)"
)

// mdManga is the part of a MangaDex manga object this tool uses.
type mdManga struct {
	ID         string `json:"id"`
	Attributes struct {
		Title       map[string]string   `json:"title"`
		AltTitles   []map[string]string `json:"altTitles"`
		Description map[string]string   `json:"description"`
		Status      string              `json:"status"`
		LastChapter string              `json:"lastChapter"`
		Demographic string              `json:"publicationDemographic"`
		Tags        []struct {
			Attributes struct {
				Name  map[string]string `json:"name"`
				Group string            `json:"group"`
			} `json:"attributes"`
		} `json:"tags"`
	} `json:"attributes"`
	Relationships []struct {
		Type       string `json:"type"`
		Attributes struct {
			Name     string `json:"name"`
			FileName string `json:"fileName"`
		} `json:"attributes"`
	} `json:"relationships"`
}

type mdList struct {
	Result string    `json:"result"`
	Data   []mdManga `json:"data"`
	Total  int       `json:"total"`
}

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
			if err := manga.Validate(m); err != nil {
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

// titleKey makes "SPY×FAMILY" and "Spy x Family" compare equal.
func titleKey(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.ReplaceAll(title, "×", "x")) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// lastChapter returns the highest English chapter number of a manga, or 0.
func lastChapter(client *http.Client, id string) int {
	req, _ := http.NewRequest("GET", apiBase+"/manga/"+id+"/aggregate?translatedLanguage[]=en", nil)
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	var agg struct {
		Volumes json.RawMessage `json:"volumes"` // an object, or [] when empty
	}
	if json.NewDecoder(resp.Body).Decode(&agg) != nil || len(agg.Volumes) == 0 || agg.Volumes[0] != '{' {
		return 0
	}
	var volumes map[string]struct {
		Chapters json.RawMessage `json:"chapters"`
	}
	if json.Unmarshal(agg.Volumes, &volumes) != nil {
		return 0
	}
	best := 0
	for _, v := range volumes {
		var chapters map[string]json.RawMessage
		if json.Unmarshal(v.Chapters, &chapters) != nil {
			continue // also [] when empty
		}
		for num := range chapters {
			if n, err := strconv.ParseFloat(num, 64); err == nil && int(n) > best {
				best = int(n)
			}
		}
	}
	return best
}

func fetch(client *http.Client, offset int) (*mdList, error) {
	q := url.Values{}
	q.Set("limit", "100")
	q.Set("offset", strconv.Itoa(offset))
	q.Add("includes[]", "author")
	q.Add("includes[]", "cover_art")
	q.Add("contentRating[]", "safe")
	q.Add("availableTranslatedLanguage[]", "en")
	q.Set("order[followedCount]", "desc")
	req, _ := http.NewRequest("GET", apiBase+"/manga?"+q.Encode(), nil)
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("MangaDex answered %s", resp.Status)
	}
	var list mdList
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, err
	}
	return &list, nil
}

var (
	mdLink   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	mdFormat = strings.NewReplacer("**", "", "__", "", "\r", "")
)

// convert maps a MangaDex manga to MangaHub's format.
func convert(md mdManga) (models.Manga, bool) {
	a := md.Attributes
	title := pickTitle(a.Title, a.AltTitles)
	if title == "" {
		return models.Manga{}, false
	}
	m := models.Manga{
		ID:     utils.Slugify(title),
		Title:  title,
		Status: a.Status,
		Genres: []string{},
	}
	for _, t := range a.Tags {
		if t.Attributes.Group == "genre" && t.Attributes.Name["en"] != "" {
			m.Genres = append(m.Genres, t.Attributes.Name["en"])
		}
	}
	if d := a.Demographic; d != "" {
		m.Genres = append(m.Genres, strings.ToUpper(d[:1])+d[1:])
	}
	if n, err := strconv.ParseFloat(a.LastChapter, 64); err == nil && n > 0 {
		m.TotalChapters = int(n)
	}
	desc := mdLink.ReplaceAllString(mdFormat.Replace(a.Description["en"]), "$1")
	desc, _, _ = strings.Cut(desc, "\n---") // drop the links footer many entries have
	desc, _, _ = strings.Cut(strings.TrimSpace(desc), "\n\n")
	m.Description = utils.Truncate(strings.Join(strings.Fields(desc), " "), 400)
	for _, r := range md.Relationships {
		switch {
		case r.Type == "author" && m.Author == "":
			m.Author = strings.TrimSpace(r.Attributes.Name)
		case r.Type == "cover_art" && r.Attributes.FileName != "":
			m.CoverURL = fmt.Sprintf("https://uploads.mangadex.org/covers/%s/%s.256.jpg", md.ID, r.Attributes.FileName)
		}
	}
	return m, true
}

// pickTitle prefers the English title, then an English alternative, then romaji.
func pickTitle(titles map[string]string, alts []map[string]string) string {
	if t := titles["en"]; t != "" {
		return t
	}
	for _, alt := range alts {
		if t := alt["en"]; t != "" {
			return t
		}
	}
	for _, lang := range []string{"ja-ro", "ko-ro", "zh-ro"} {
		if t := titles[lang]; t != "" {
			return t
		}
	}
	for _, t := range titles {
		return t
	}
	return ""
}
