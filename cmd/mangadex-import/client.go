package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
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
