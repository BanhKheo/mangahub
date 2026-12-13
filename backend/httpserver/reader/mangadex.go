// Package reader serves cover art and chapter pages from MangaDex.
//
// Browsers cannot load MangaDex images directly: uploads.mangadex.org and the
// MangaDex@Home nodes answer cross-site image requests with an anti-bot
// challenge. The API server fetches the images itself and serves them under
// /reader. It never takes a URL from the client: covers are looked up by
// MangaHub manga id and pages by MangaDex chapter id and page number, so the
// routes cannot be used as an open proxy.
//
// MangaDex rules this package follows: a descriptive User-Agent, requests to
// api.mangadex.org kept under 5 per second, at-home base URLs reused for at
// most 10 minutes (MangaDex guarantees 15), and a report to MangaDex@Home for
// every page fetched from a node outside mangadex.org. The web UI credits
// MangaDex and the scanlation group on every chapter.
package reader

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	apiBase     = "https://api.mangadex.org"
	uploadsBase = "https://uploads.mangadex.org"
	reportURL   = "https://api.mangadex.network/report"
	userAgent   = "MangaHub/1.0 (university network programming project)"

	apiInterval = 220 * time.Millisecond // stays under MangaDex's 5 requests per second
	homeTTL     = 10 * time.Minute
	feedTTL     = 10 * time.Minute
	missTTL     = time.Hour // how long "not on MangaDex" is remembered
	detailsTTL  = 24 * time.Hour // how long a title's languages are trusted
	maxImage    = 20 << 20
	maxJSON     = 4 << 20
)

// ErrNotFound means MangaDex has no match for the request.
var ErrNotFound = errors.New("not found on MangaDex")

var (
	uuidRe     = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	coverURLRe = regexp.MustCompile(`/covers/([0-9a-f-]{36})/([^/?#]+)`)
	thumbRe    = regexp.MustCompile(`\.(256|512)\.jpg$`)
	// Pornographic titles and chapters are left out of every request.
	contentRatings = []string{"safe", "suggestive", "erotica"}
)

// Client talks to MangaDex and caches what it learns.
type Client struct {
	http    *http.Client
	log     *slog.Logger
	tick    *time.Ticker
	images  *imageCache
	reports chan report

	mu     sync.Mutex
	titles map[string]titleEntry // by MangaHub manga id
	homes  map[string]homeEntry  // by MangaDex chapter id
	feeds  map[string]feedEntry  // by mangadex id + language + offset
}

type titleEntry struct {
	MangaDexID string
	CoverFile  string
	// OriginalLanguage is MangaDex's code, e.g. "ja", "ko", "zh". Languages
	// lists the languages it has chapters in (availableTranslatedLanguages).
	// langKnown tells both apart from "not asked yet"; langAt is when they
	// were last asked, since new translations appear.
	OriginalLanguage string
	Languages        []string
	langKnown        bool
	langAt           time.Time
	at               time.Time
}

type homeEntry struct {
	base  string
	hash  string
	files []string
	at    time.Time
}

type feedEntry struct {
	page ChapterPage
	at   time.Time
}

// Chapter is one readable (or externally hosted) chapter.
type Chapter struct {
	ID          string `json:"id"`
	Chapter     string `json:"chapter"`
	Volume      string `json:"volume,omitempty"`
	Title       string `json:"title,omitempty"`
	Pages       int    `json:"pages"`
	Group       string `json:"group,omitempty"`
	ExternalURL string `json:"external_url,omitempty"`
}

// ChapterPage is one page of a manga's chapter list.
type ChapterPage struct {
	Items  []Chapter `json:"items"`
	Total  int       `json:"total"`
	Limit  int       `json:"limit"`
	Offset int       `json:"offset"`
}

// NewClient returns a client and starts its report sender, which runs for
// the life of the process.
func NewClient(log *slog.Logger) *Client {
	c := &Client{
		http:    &http.Client{Timeout: 20 * time.Second},
		log:     log,
		tick:    time.NewTicker(apiInterval),
		images:  newImageCache(96 << 20),
		reports: make(chan report, 64),
		titles:  map[string]titleEntry{},
		homes:   map[string]homeEntry{},
		feeds:   map[string]feedEntry{},
	}
	go c.sendReports()
	return c
}

// Title finds a manga on MangaDex. A MangaDex cover URL in the catalogue gives
// the answer directly; otherwise the title is searched once and remembered.
func (c *Client) Title(ctx context.Context, id, title, coverURL string) (titleEntry, error) {
	c.mu.Lock()
	e, ok := c.titles[id]
	c.mu.Unlock()
	if ok && (e.MangaDexID != "" || time.Since(e.at) < missTTL) {
		if e.MangaDexID == "" {
			return e, ErrNotFound
		}
		return e, nil
	}

	if m := coverURLRe.FindStringSubmatch(coverURL); m != nil {
		e = titleEntry{MangaDexID: m[1], CoverFile: thumbRe.ReplaceAllString(m[2], ""), at: time.Now()}
	} else {
		var err error
		if e, err = c.search(ctx, title); err != nil && !errors.Is(err, ErrNotFound) {
			return e, err
		}
	}
	c.mu.Lock()
	c.titles[id] = e
	c.mu.Unlock()
	if e.MangaDexID == "" {
		return e, ErrNotFound
	}
	return e, nil
}

func (c *Client) search(ctx context.Context, title string) (titleEntry, error) {
	q := url.Values{"title": {title}, "limit": {"5"}, "includes[]": {"cover_art"}, "order[relevance]": {"desc"}}
	q["contentRating[]"] = contentRatings
	var res struct {
		Data []struct {
			ID         string `json:"id"`
			Attributes struct {
				Title            map[string]string   `json:"title"`
				AltTitles        []map[string]string `json:"altTitles"`
				OriginalLanguage string              `json:"originalLanguage"`
				Languages        []string            `json:"availableTranslatedLanguages"`
			} `json:"attributes"`
			Relationships []struct {
				Type       string `json:"type"`
				Attributes struct {
					FileName string `json:"fileName"`
				} `json:"attributes"`
			} `json:"relationships"`
		} `json:"data"`
	}
	if err := c.getJSON(ctx, "/manga?"+q.Encode(), &res); err != nil {
		return titleEntry{at: time.Now()}, err
	}
	if len(res.Data) == 0 {
		return titleEntry{at: time.Now()}, ErrNotFound
	}
	// Prefer an exact title match; the search also returns spin-offs.
	best := 0
	want := normalize(title)
found:
	for i, d := range res.Data {
		var names []string
		for _, v := range d.Attributes.Title {
			names = append(names, v)
		}
		for _, alt := range d.Attributes.AltTitles {
			for _, v := range alt {
				names = append(names, v)
			}
		}
		for _, v := range names {
			if normalize(v) == want {
				best = i
				break found
			}
		}
	}
	d := res.Data[best]
	now := time.Now()
	e := titleEntry{MangaDexID: d.ID, OriginalLanguage: d.Attributes.OriginalLanguage, Languages: d.Attributes.Languages, langKnown: true, langAt: now, at: now}
	for _, r := range d.Relationships {
		if r.Type == "cover_art" {
			e.CoverFile = r.Attributes.FileName
		}
	}
	return e, nil
}

// Details fills in the language a title was first published in and the
// languages it has chapters in, asking MangaDex when the search did not
// already say or the answer is a day old. When MangaDex cannot be reached it
// returns e as it was (langKnown false if never asked); the next call tries
// again.
func (c *Client) Details(ctx context.Context, id string, e titleEntry) titleEntry {
	if e.langKnown && time.Since(e.langAt) < detailsTTL {
		return e
	}
	var res struct {
		Data struct {
			Attributes struct {
				OriginalLanguage string   `json:"originalLanguage"`
				Languages        []string `json:"availableTranslatedLanguages"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := c.getJSON(ctx, "/manga/"+url.PathEscape(e.MangaDexID), &res); err != nil {
		return e
	}
	a := res.Data.Attributes
	e.OriginalLanguage, e.Languages, e.langKnown, e.langAt = a.OriginalLanguage, a.Languages, true, time.Now()
	c.mu.Lock()
	c.titles[id] = e
	c.mu.Unlock()
	return e
}

// Chapters lists a manga's chapters in one language, in reading order.
func (c *Client) Chapters(ctx context.Context, mangaDexID, lang string, offset int) (ChapterPage, error) {
	key := mangaDexID + "|" + lang + "|" + fmt.Sprint(offset)
	c.mu.Lock()
	f, ok := c.feeds[key]
	c.mu.Unlock()
	if ok && time.Since(f.at) < feedTTL {
		return f.page, nil
	}

	const limit = 100
	q := url.Values{
		"translatedLanguage[]": {lang},
		"order[volume]":        {"asc"},
		"order[chapter]":       {"asc"},
		"includes[]":           {"scanlation_group"},
		"limit":                {fmt.Sprint(limit)},
		"offset":               {fmt.Sprint(offset)},
	}
	q["contentRating[]"] = contentRatings
	var res struct {
		Total int `json:"total"`
		Data  []struct {
			ID         string `json:"id"`
			Attributes struct {
				Chapter       *string `json:"chapter"`
				Volume        *string `json:"volume"`
				Title         *string `json:"title"`
				Pages         int     `json:"pages"`
				ExternalURL   *string `json:"externalUrl"`
				IsUnavailable bool    `json:"isUnavailable"`
			} `json:"attributes"`
			Relationships []struct {
				Type       string `json:"type"`
				Attributes struct {
					Name string `json:"name"`
				} `json:"attributes"`
			} `json:"relationships"`
		} `json:"data"`
	}
	if err := c.getJSON(ctx, "/manga/"+mangaDexID+"/feed?"+q.Encode(), &res); err != nil {
		return ChapterPage{}, err
	}
	page := ChapterPage{Items: []Chapter{}, Total: res.Total, Limit: limit, Offset: offset}
	for _, d := range res.Data {
		a := d.Attributes
		if a.IsUnavailable || (a.Pages == 0 && a.ExternalURL == nil) {
			continue
		}
		ch := Chapter{ID: d.ID, Chapter: deref(a.Chapter), Volume: deref(a.Volume), Title: deref(a.Title), Pages: a.Pages, ExternalURL: deref(a.ExternalURL)}
		var groups []string
		for _, r := range d.Relationships {
			if r.Type == "scanlation_group" && r.Attributes.Name != "" {
				groups = append(groups, r.Attributes.Name)
			}
		}
		ch.Group = strings.Join(groups, ", ")
		page.Items = append(page.Items, ch)
	}
	c.mu.Lock()
	c.feeds[key] = feedEntry{page: page, at: time.Now()}
	c.mu.Unlock()
	return page, nil
}

// PageCount returns how many pages a chapter has on its image server.
func (c *Client) PageCount(ctx context.Context, chapterID string) (int, error) {
	h, err := c.home(ctx, chapterID, false)
	if err != nil {
		return 0, err
	}
	return len(h.files), nil
}

// Page returns one chapter page (the compressed "data-saver" version).
func (c *Client) Page(ctx context.Context, chapterID string, n int) ([]byte, string, error) {
	cacheKey := "page:" + chapterID + ":" + fmt.Sprint(n)
	if img, ok := c.images.get(cacheKey); ok {
		return img.data, img.contentType, nil
	}
	for attempt := 0; attempt < 2; attempt++ {
		h, err := c.home(ctx, chapterID, attempt > 0)
		if err != nil {
			return nil, "", err
		}
		if n < 0 || n >= len(h.files) {
			return nil, "", ErrNotFound
		}
		u := h.base + "/data-saver/" + h.hash + "/" + h.files[n]
		data, ctype, cached, took, err := c.fetchImage(ctx, u)
		c.queueReport(u, err == nil, len(data), took, cached)
		if err == nil {
			c.images.put(cacheKey, data, ctype)
			return data, ctype, nil
		}
		// A MangaDex@Home node can go away; ask for a fresh one once.
		c.log.Warn("MangaDex page fetch failed", "chapter", chapterID, "page", n, "error", err)
	}
	return nil, "", fmt.Errorf("MangaDex image server did not answer")
}

// Cover returns a 256px cover thumbnail.
func (c *Client) Cover(ctx context.Context, e titleEntry) ([]byte, string, error) {
	if e.CoverFile == "" {
		return nil, "", ErrNotFound
	}
	key := "cover:" + e.MangaDexID + "/" + e.CoverFile
	if img, ok := c.images.get(key); ok {
		return img.data, img.contentType, nil
	}
	data, ctype, _, _, err := c.fetchImage(ctx, uploadsBase+"/covers/"+e.MangaDexID+"/"+e.CoverFile+".256.jpg")
	if err != nil {
		return nil, "", err
	}
	c.images.put(key, data, ctype)
	return data, ctype, nil
}

func (c *Client) home(ctx context.Context, chapterID string, fresh bool) (homeEntry, error) {
	c.mu.Lock()
	h, ok := c.homes[chapterID]
	c.mu.Unlock()
	if ok && !fresh && time.Since(h.at) < homeTTL {
		return h, nil
	}
	var res struct {
		BaseURL string `json:"baseUrl"`
		Chapter struct {
			Hash      string   `json:"hash"`
			DataSaver []string `json:"dataSaver"`
		} `json:"chapter"`
	}
	if err := c.getJSON(ctx, "/at-home/server/"+chapterID, &res); err != nil {
		return homeEntry{}, err
	}
	if res.BaseURL == "" || len(res.Chapter.DataSaver) == 0 {
		return homeEntry{}, ErrNotFound
	}
	h = homeEntry{base: res.BaseURL, hash: res.Chapter.Hash, files: res.Chapter.DataSaver, at: time.Now()}
	c.mu.Lock()
	c.homes[chapterID] = h
	c.mu.Unlock()
	return h, nil
}

// getJSON calls api.mangadex.org, waiting for the rate limiter first.
func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	select {
	case <-c.tick.C:
	case <-ctx.Done():
		return ctx.Err()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("MangaDex request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("MangaDex answered %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxJSON)).Decode(out)
}

func (c *Client) fetchImage(ctx context.Context, u string) (data []byte, ctype string, cached bool, took time.Duration, err error) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, "", false, 0, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", false, time.Since(start), err
	}
	defer resp.Body.Close()
	ctype = resp.Header.Get("Content-Type")
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(ctype, "image/") {
		return nil, "", false, time.Since(start), fmt.Errorf("image request answered %s (%s)", resp.Status, ctype)
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, maxImage))
	cached = strings.HasPrefix(resp.Header.Get("X-Cache"), "HIT")
	return data, ctype, cached, time.Since(start), err
}

// report is what MangaDex@Home asks clients to send for every node image.
type report struct {
	URL      string `json:"url"`
	Success  bool   `json:"success"`
	Bytes    int    `json:"bytes"`
	Duration int64  `json:"duration"`
	Cached   bool   `json:"cached"`
}

func (c *Client) queueReport(u string, ok bool, n int, took time.Duration, cached bool) {
	if pu, err := url.Parse(u); err != nil || strings.HasSuffix(pu.Hostname(), "mangadex.org") {
		return // only MangaDex@Home nodes are reported
	}
	select {
	case c.reports <- report{URL: u, Success: ok, Bytes: n, Duration: took.Milliseconds(), Cached: cached}:
	default: // never slow a reader down for a report
	}
}

func (c *Client) sendReports() {
	for r := range c.reports {
		body, _ := json.Marshal(r)
		req, err := http.NewRequest(http.MethodPost, reportURL, bytes.NewReader(body))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", userAgent)
		if resp, err := c.http.Do(req); err == nil {
			resp.Body.Close()
		}
	}
}

// ValidChapterID reports whether s looks like a MangaDex chapter id.
func ValidChapterID(s string) bool { return uuidRe.MatchString(s) }

func normalize(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127)
	}), " ")
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
