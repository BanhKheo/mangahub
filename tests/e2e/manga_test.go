package e2e

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestAcceptanceManga(t *testing.T) {
	s := startWith(t, catalog)
	alice := s.register(t, "alice")

	search := func(t *testing.T, query string) pageResp {
		t.Helper()
		var p pageResp
		if code := s.call(t, "GET", "/manga"+query, "", nil, &p); code != http.StatusOK {
			t.Fatalf("GET /manga%s: %d %s", query, code, p.Error)
		}
		return p
	}

	t.Run("TC-MANGA-01 list returns every manga sorted by title", func(t *testing.T) {
		p := search(t, "")
		want := []string{"berserk", "dead-tube", "death-note", "frieren", "fruits-basket", "nana", "one-piece"}
		if p.Total != catalogSize || !slices.Equal(ids(p.Items), want) || p.Limit != 20 || p.Offset != 0 {
			t.Fatalf("list: total %d limit %d offset %d ids %v", p.Total, p.Limit, p.Offset, ids(p.Items))
		}
	})
	t.Run("TC-MANGA-02 search by title is case-insensitive and partial", func(t *testing.T) {
		for _, q := range []string{"one%20piece", "ONE%20PIECE", "piec"} {
			if p := search(t, "?q="+q); p.Total != 1 || p.Items[0].ID != "one-piece" {
				t.Errorf("q=%s: %v", q, ids(p.Items))
			}
		}
	})
	t.Run("TC-MANGA-03 search by author", func(t *testing.T) {
		if p := search(t, "?q=miura"); p.Total != 1 || p.Items[0].ID != "berserk" {
			t.Errorf("author: %v", ids(p.Items))
		}
	})
	t.Run("TC-MANGA-04 search by id", func(t *testing.T) {
		if p := search(t, "?q=fruits-basket"); p.Total != 1 || p.Items[0].ID != "fruits-basket" {
			t.Errorf("id: %v", ids(p.Items))
		}
	})
	t.Run("TC-MANGA-05 filter by genre (case-insensitive)", func(t *testing.T) {
		if p := search(t, "?genre=ROMANCE"); !slices.Equal(ids(p.Items), []string{"fruits-basket", "nana"}) {
			t.Errorf("genre: %v", ids(p.Items))
		}
	})
	t.Run("TC-MANGA-06 filter by status", func(t *testing.T) {
		want := map[string][]string{
			"ongoing":   {"frieren", "one-piece"},
			"completed": {"death-note", "fruits-basket"},
			"hiatus":    {"berserk", "nana"},
			"cancelled": {"dead-tube"},
		}
		for st, w := range want {
			if p := search(t, "?status="+st); !slices.Equal(ids(p.Items), w) {
				t.Errorf("status %s: %v", st, ids(p.Items))
			}
		}
	})
	t.Run("TC-MANGA-07 query, genre and status combine", func(t *testing.T) {
		if p := search(t, "?genre=seinen&status=hiatus"); !slices.Equal(ids(p.Items), []string{"berserk"}) {
			t.Errorf("genre+status: %v", ids(p.Items))
		}
		if p := search(t, "?q=death&genre=shounen&status=completed"); !slices.Equal(ids(p.Items), []string{"death-note"}) {
			t.Errorf("q+genre+status: %v", ids(p.Items))
		}
	})
	t.Run("TC-MANGA-08 no match returns 200 with an empty list", func(t *testing.T) {
		code, _, body := s.raw(t, "GET", "/manga?q=zzzz-nothing", nil, "")
		if code != http.StatusOK || !strings.Contains(body, `"items":[]`) || !strings.Contains(body, `"total":0`) {
			t.Errorf("empty search: %d %s", code, body)
		}
	})
	t.Run("TC-MANGA-09 pagination with limit and offset", func(t *testing.T) {
		p1, p2, p4 := search(t, "?limit=3&offset=0"), search(t, "?limit=3&offset=3"), search(t, "?limit=3&offset=6")
		all := append(append(ids(p1.Items), ids(p2.Items)...), ids(p4.Items)...)
		if p1.Total != catalogSize || len(p1.Items) != 3 || len(p2.Items) != 3 || len(p4.Items) != 1 ||
			!slices.Equal(all, ids(search(t, "").Items)) {
			t.Errorf("pages: %v %v %v", ids(p1.Items), ids(p2.Items), ids(p4.Items))
		}
		if p := search(t, "?offset=100"); len(p.Items) != 0 || p.Total != catalogSize {
			t.Errorf("past the end: %+v", p)
		}
	})
	t.Run("TC-MANGA-10 invalid search parameters are 400", func(t *testing.T) {
		for _, q := range []string{"limit=abc", "offset=xyz", "limit=101", "limit=-1", "offset=-1", "status=finished",
			"q=" + strings.Repeat("a", 101)} {
			var p pageResp
			code := s.call(t, "GET", "/manga?"+q, "", nil, &p)
			expectStatus(t, q, code, http.StatusBadRequest, p.Error)
		}
	})
	t.Run("TC-MANGA-11 SQL injection and LIKE wildcards are treated as text", func(t *testing.T) {
		for _, q := range []string{"'%20OR%20'1'%3D'1", "one'%3B%20DROP%20TABLE%20manga%3B%20--", "%25", "_", "%5C"} {
			if p := search(t, "?q="+q); p.Total != 0 {
				t.Errorf("q=%s matched %v", q, ids(p.Items))
			}
		}
		if p := search(t, ""); p.Total != catalogSize {
			t.Errorf("catalog changed after injection attempts: %d", p.Total)
		}
	})
	t.Run("TC-MANGA-12 non-ASCII search works", func(t *testing.T) {
		if p := search(t, "?q=%E3%83%AF%E3%83%B3%E3%83%94%E3%83%BC%E3%82%B9"); p.Total != 0 {
			t.Errorf("unicode query: %+v", p)
		}
	})
	t.Run("TC-MANGA-13 details have every field", func(t *testing.T) {
		var m mangaResp
		code := s.call(t, "GET", "/manga/one-piece", "", nil, &m)
		if code != http.StatusOK || m.Title != "One Piece" || m.Author != "Oda Eiichiro" || len(m.Genres) != 3 ||
			m.Status != "ongoing" || m.TotalChapters != 1100 || m.Description == "" || m.MyEntry != nil {
			t.Fatalf("details: %d %+v", code, m)
		}
	})
	t.Run("TC-MANGA-14 unknown manga is 404", func(t *testing.T) {
		for _, id := range []string{"nope", "ONE-PIECE", "one-piece%27%20OR%201%3D1"} {
			var m mangaResp
			code := s.call(t, "GET", "/manga/"+id, "", nil, &m)
			expectStatus(t, id, code, http.StatusNotFound, m.Error)
		}
	})
	t.Run("TC-MANGA-15 details include my progress when logged in", func(t *testing.T) {
		s.call(t, "POST", "/users/library", alice, map[string]any{"manga_id": "berserk", "status": "reading", "current_chapter": 40}, nil)
		var m mangaResp
		s.call(t, "GET", "/manga/berserk", alice, nil, &m)
		if m.MyEntry == nil || m.MyEntry.CurrentChapter != 40 || m.MyEntry.Status != "reading" {
			t.Errorf("with token: %+v", m.MyEntry)
		}
		m = mangaResp{}
		s.call(t, "GET", "/manga/berserk", "", nil, &m)
		if m.MyEntry != nil {
			t.Errorf("without token: %+v", m.MyEntry)
		}
		m = mangaResp{}
		s.call(t, "GET", "/manga/nana", alice, nil, &m)
		if m.MyEntry != nil {
			t.Errorf("manga not in library: %+v", m.MyEntry)
		}
	})
	t.Run("TC-MANGA-16 an invalid token on a public endpoint is ignored", func(t *testing.T) {
		var m mangaResp
		if code := s.call(t, "GET", "/manga/berserk", "garbage", nil, &m); code != http.StatusOK || m.MyEntry != nil {
			t.Errorf("got %d %+v", code, m)
		}
	})
}
