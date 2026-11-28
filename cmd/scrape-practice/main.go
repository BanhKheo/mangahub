// Command scrape-practice is the web scraping exercise of the data
// collection part: it scrapes quotes from quotes.toscrape.com (a site made
// for practicing) and calls httpbin.org to inspect the requests it sends.
// It waits between requests and identifies itself with a User-Agent.
//
//	go run ./cmd/scrape-practice -pages 2 -out data/practice/quotes.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const userAgent = "MangaHub-Student-Project/1.0 (IT096IU scraping practice)"

type quote struct {
	Text   string   `json:"text"`
	Author string   `json:"author"`
	Tags   []string `json:"tags"`
}

func main() {
	pages := flag.Int("pages", 2, "quote pages to scrape (10 quotes each)")
	out := flag.String("out", "data/practice/quotes.json", "output file")
	flag.Parse()
	client := &http.Client{Timeout: 15 * time.Second}

	var quotes []quote
	for p := 1; p <= *pages; p++ {
		doc, err := getHTML(client, fmt.Sprintf("https://quotes.toscrape.com/page/%d/", p))
		if err != nil {
			log.Fatalf("page %d: %v", p, err)
		}
		found := parseQuotes(doc)
		log.Printf("page %d: %d quotes", p, len(found))
		quotes = append(quotes, found...)
		time.Sleep(time.Second)
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		log.Fatal(err)
	}
	data, _ := json.MarshalIndent(quotes, "", "  ")
	if err := os.WriteFile(*out, append(data, '\n'), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Wrote %d quotes to %s\n", len(quotes), *out)

	// httpbin echoes requests back: useful to see what a client really sends.
	var echo struct {
		Headers map[string]string `json:"headers"`
	}
	if err := getJSON(client, "https://httpbin.org/headers", &echo); err != nil {
		log.Fatalf("httpbin: %v", err)
	}
	fmt.Printf("httpbin.org saw our User-Agent as: %s\n", echo.Headers["User-Agent"])
	var sample struct {
		Slideshow struct {
			Title  string `json:"title"`
			Slides []struct {
				Title string `json:"title"`
			} `json:"slides"`
		} `json:"slideshow"`
	}
	if err := getJSON(client, "https://httpbin.org/json", &sample); err != nil {
		log.Fatalf("httpbin: %v", err)
	}
	fmt.Printf("httpbin.org/json: slideshow %q with %d slides\n", sample.Slideshow.Title, len(sample.Slideshow.Slides))
}

func get(client *http.Client, url string) (io.ReadCloser, error) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s answered %s", url, resp.Status)
	}
	return resp.Body, nil
}

func getHTML(client *http.Client, url string) (*html.Node, error) {
	body, err := get(client, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return html.Parse(body)
}

func getJSON(client *http.Client, url string, v any) error {
	body, err := get(client, url)
	if err != nil {
		return err
	}
	defer body.Close()
	return json.NewDecoder(body).Decode(v)
}

// parseQuotes finds every <div class="quote"> and reads its text, author and tags.
func parseQuotes(doc *html.Node) []quote {
	var quotes []quote
	walk(doc, func(n *html.Node) {
		if !hasClass(n, "div", "quote") {
			return
		}
		var q quote
		walk(n, func(c *html.Node) {
			switch {
			case hasClass(c, "span", "text"):
				q.Text = strings.Trim(text(c), "“”\" ")
			case hasClass(c, "small", "author"):
				q.Author = text(c)
			case hasClass(c, "a", "tag"):
				q.Tags = append(q.Tags, text(c))
			}
		})
		quotes = append(quotes, q)
	})
	return quotes
}

func walk(n *html.Node, visit func(*html.Node)) {
	visit(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, visit)
	}
}

func hasClass(n *html.Node, tag, class string) bool {
	if n.Type != html.ElementNode || n.Data != tag {
		return false
	}
	for _, a := range n.Attr {
		if a.Key == "class" && strings.Contains(" "+a.Val+" ", " "+class+" ") {
			return true
		}
	}
	return false
}

func text(n *html.Node) string {
	var b strings.Builder
	walk(n, func(c *html.Node) {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	})
	return strings.TrimSpace(b.String())
}
