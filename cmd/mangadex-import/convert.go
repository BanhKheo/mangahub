package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"mangahub/pkg/models"
	"mangahub/pkg/utils"
)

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
