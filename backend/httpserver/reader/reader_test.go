package reader

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

func TestTitleFromCoverURL(t *testing.T) {
	c := NewClient(slog.New(slog.NewTextHandler(io.Discard, nil)))
	// A MangaDex cover URL in the catalogue is enough; no network call is made.
	e, err := c.Title(context.Background(), "solo-leveling", "Solo Leveling",
		"https://uploads.mangadex.org/covers/32d76d19-8a05-4db0-9fc2-e0b0648fe9d0/e90bdc47-c8b9-4df7-b2c0-17641b645ee1.jpg.256.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if e.MangaDexID != "32d76d19-8a05-4db0-9fc2-e0b0648fe9d0" {
		t.Errorf("MangaDexID = %q", e.MangaDexID)
	}
	if e.CoverFile != "e90bdc47-c8b9-4df7-b2c0-17641b645ee1.jpg" {
		t.Errorf("CoverFile = %q, want the file without the .256.jpg thumbnail suffix", e.CoverFile)
	}
}

func TestValidChapterID(t *testing.T) {
	for id, want := range map[string]bool{
		"a9d56469-b8d7-4bc5-8203-44c289b1c53a": true,
		"../../etc/passwd":                     false,
		"A9D56469-B8D7-4BC5-8203-44C289B1C53A": false,
		"":                                     false,
	} {
		if got := ValidChapterID(id); got != want {
			t.Errorf("ValidChapterID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestNormalize(t *testing.T) {
	if normalize("Frieren: Beyond Journey's End") != normalize("frieren beyond journey s end") {
		t.Error("punctuation and case should not matter")
	}
}

func TestImageCacheEvictsLeastRecentlyUsed(t *testing.T) {
	c := newImageCache(40)
	c.put("a", make([]byte, 10), "image/jpeg")
	c.put("b", make([]byte, 10), "image/jpeg")
	c.put("c", make([]byte, 10), "image/jpeg")
	c.get("a") // a is now the most recently used
	c.put("d", make([]byte, 10), "image/jpeg")
	c.put("e", make([]byte, 10), "image/jpeg")
	if _, ok := c.get("b"); ok {
		t.Error("b should have been evicted first")
	}
	if _, ok := c.get("a"); !ok {
		t.Error("a was used recently and should stay")
	}
	if c.size > c.max {
		t.Errorf("size %d is over max %d", c.size, c.max)
	}
}
