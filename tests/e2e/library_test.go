package e2e

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestAcceptanceLibrary(t *testing.T) {
	s := startWith(t, catalog)
	alice := s.register(t, "alice")
	bob := s.register(t, "bob")

	add := func(t *testing.T, token string, body map[string]any) (int, entryResp) {
		t.Helper()
		var e entryResp
		return s.call(t, "POST", "/users/library", token, body, &e), e
	}
	update := func(t *testing.T, token string, body map[string]any) (int, entryResp) {
		t.Helper()
		var e entryResp
		return s.call(t, "PUT", "/users/progress", token, body, &e), e
	}
	entry := func(t *testing.T, id string) *entryResp {
		t.Helper()
		var lib libResp
		s.call(t, "GET", "/users/library", alice, nil, &lib)
		for _, e := range lib.Items {
			if e.MangaID == id {
				return &e
			}
		}
		return nil
	}

	t.Run("TC-LIB-01 add with defaults: plan_to_read, chapter 0", func(t *testing.T) {
		code, e := add(t, alice, map[string]any{"manga_id": "one-piece"})
		if code != http.StatusCreated || e.Status != "plan_to_read" || e.CurrentChapter != 0 || e.MangaTitle != "One Piece" ||
			e.TotalChapters != 1100 || e.UpdatedAt == 0 {
			t.Fatalf("add: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-02 add with status, chapter and rating", func(t *testing.T) {
		code, e := add(t, alice, map[string]any{"manga_id": "berserk", "status": "reading", "current_chapter": 50, "rating": 8})
		if code != http.StatusCreated || e.Status != "reading" || e.CurrentChapter != 50 || e.Rating != 8 {
			t.Fatalf("add: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-03 status spellings are normalized", func(t *testing.T) {
		for id, st := range map[string]string{"fruits-basket": "plan-to-read", "nana": "On-Hold", "dead-tube": "DROPPED"} {
			code, e := add(t, alice, map[string]any{"manga_id": id, "status": st})
			want := strings.ReplaceAll(strings.ToLower(st), "-", "_")
			if code != http.StatusCreated || e.Status != want {
				t.Errorf("%s as %s: %d %+v", id, st, code, e)
			}
		}
	})
	t.Run("TC-LIB-04 adding a finished series as completed sets the last chapter", func(t *testing.T) {
		code, e := add(t, alice, map[string]any{"manga_id": "death-note", "status": "completed", "rating": 10})
		if code != http.StatusCreated || e.CurrentChapter != 108 || e.Status != "completed" {
			t.Fatalf("add completed: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-05 adding the same manga twice is 409", func(t *testing.T) {
		code, e := add(t, alice, map[string]any{"manga_id": "one-piece", "status": "reading"})
		expectStatus(t, "duplicate", code, http.StatusConflict, e.Error)
	})
	t.Run("TC-LIB-06 adding an unknown manga is 404", func(t *testing.T) {
		code, e := add(t, alice, map[string]any{"manga_id": "no-such-manga"})
		expectStatus(t, "unknown manga", code, http.StatusNotFound, e.Error)
	})
	t.Run("TC-LIB-07 invalid add requests are 400", func(t *testing.T) {
		cases := map[string]map[string]any{
			"missing manga_id": {"status": "reading"},
			"bad status":       {"manga_id": "frieren", "status": "finished"},
			"chapter too high": {"manga_id": "frieren", "current_chapter": 1}, // frieren lists 0 chapters
			"negative chapter": {"manga_id": "frieren", "current_chapter": -1},
			"rating 11":        {"manga_id": "frieren", "rating": 11},
			"rating -1":        {"manga_id": "frieren", "rating": -1},
			"chapter as text":  {"manga_id": "frieren", "current_chapter": "ten"},
		}
		for name, body := range cases {
			code, e := add(t, alice, body)
			expectStatus(t, name, code, http.StatusBadRequest, e.Error)
		}
		if entry(t, "frieren") != nil {
			t.Error("a rejected request added frieren")
		}
	})
	t.Run("TC-LIB-08 a manga listing 0 chapters accepts only chapter 0", func(t *testing.T) {
		code, e := add(t, alice, map[string]any{"manga_id": "frieren", "status": "reading", "current_chapter": 500})
		expectStatus(t, "chapter 500 of 0", code, http.StatusBadRequest, e.Error)
		code, e = add(t, alice, map[string]any{"manga_id": "frieren", "status": "reading", "current_chapter": 0})
		if code != http.StatusCreated || e.CurrentChapter != 0 {
			t.Fatalf("frieren: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-09 list returns every entry with a total", func(t *testing.T) {
		var lib libResp
		code := s.call(t, "GET", "/users/library", alice, nil, &lib)
		if code != http.StatusOK || lib.Total != 7 || len(lib.Items) != 7 {
			t.Fatalf("library: %d total %d items %d", code, lib.Total, len(lib.Items))
		}
		for _, e := range lib.Items {
			if e.MangaTitle == "" || e.UpdatedAt == 0 {
				t.Errorf("incomplete entry %+v", e)
			}
		}
	})
	t.Run("TC-LIB-10 list filtered by status", func(t *testing.T) {
		var lib libResp
		s.call(t, "GET", "/users/library?status=reading", alice, nil, &lib)
		var got []string
		for _, e := range lib.Items {
			got = append(got, e.MangaID)
		}
		slices.Sort(got)
		if !slices.Equal(got, []string{"berserk", "frieren"}) {
			t.Errorf("reading: %v", got)
		}
		lib = libResp{}
		code := s.call(t, "GET", "/users/library?status=bogus", alice, nil, &lib)
		expectStatus(t, "bad status filter", code, http.StatusBadRequest, lib.Error)
	})
	t.Run("TC-LIB-11 progress update on a planned manga moves it to reading", func(t *testing.T) {
		code, e := update(t, alice, map[string]any{"manga_id": "one-piece", "current_chapter": 10})
		if code != http.StatusOK || e.CurrentChapter != 10 || e.Status != "reading" {
			t.Fatalf("update: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-12 reaching the last chapter of a finished series completes it", func(t *testing.T) {
		code, e := update(t, alice, map[string]any{"manga_id": "fruits-basket", "current_chapter": 136})
		if code != http.StatusOK || e.Status != "completed" {
			t.Fatalf("update: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-13 updating only the rating keeps chapter and status", func(t *testing.T) {
		code, e := update(t, alice, map[string]any{"manga_id": "berserk", "rating": 9})
		if code != http.StatusOK || e.Rating != 9 || e.CurrentChapter != 50 || e.Status != "reading" {
			t.Fatalf("rating: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-14 updating only the status keeps chapter and rating", func(t *testing.T) {
		code, e := update(t, alice, map[string]any{"manga_id": "berserk", "status": "on-hold"})
		if code != http.StatusOK || e.Status != "on_hold" || e.CurrentChapter != 50 || e.Rating != 9 {
			t.Fatalf("status: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-15 invalid updates are 400 and change nothing", func(t *testing.T) {
		cases := map[string]map[string]any{
			"nothing to update": {"manga_id": "one-piece"},
			"missing manga_id":  {"current_chapter": 5},
			"chapter too high":  {"manga_id": "one-piece", "current_chapter": 1101},
			"negative chapter":  {"manga_id": "one-piece", "current_chapter": -5},
			"bad status":        {"manga_id": "one-piece", "status": "finished"},
			"rating 11":         {"manga_id": "one-piece", "rating": 11},
		}
		for name, body := range cases {
			code, e := update(t, alice, body)
			expectStatus(t, name, code, http.StatusBadRequest, e.Error)
		}
		if e := entry(t, "one-piece"); e == nil || e.CurrentChapter != 10 || e.Status != "reading" || e.Rating != 0 {
			t.Errorf("entry changed: %+v", e)
		}
		_, e := update(t, alice, map[string]any{"manga_id": "one-piece", "current_chapter": 1101})
		if !strings.Contains(e.Error, "out of range") || !strings.Contains(e.Error, "0-1100") {
			t.Errorf("range error should name the valid range: %q", e.Error)
		}
	})
	t.Run("TC-LIB-16 updating a manga that is not in the library is 404", func(t *testing.T) {
		code, e := update(t, bob, map[string]any{"manga_id": "one-piece", "current_chapter": 1})
		expectStatus(t, "not in library", code, http.StatusNotFound, e.Error)
	})
	t.Run("TC-LIB-17 remove is 204, removing again is 404", func(t *testing.T) {
		if code := s.call(t, "DELETE", "/users/library/nana", alice, nil, nil); code != http.StatusNoContent {
			t.Fatalf("remove: %d", code)
		}
		if entry(t, "nana") != nil {
			t.Error("nana is still in the library")
		}
		var e entryResp
		code := s.call(t, "DELETE", "/users/library/nana", alice, nil, &e)
		expectStatus(t, "remove again", code, http.StatusNotFound, e.Error)
	})
	t.Run("TC-LIB-18 a removed manga can be added again", func(t *testing.T) {
		if code, e := add(t, alice, map[string]any{"manga_id": "nana"}); code != http.StatusCreated {
			t.Fatalf("re-add: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-19 users only see and change their own library", func(t *testing.T) {
		var lib libResp
		s.call(t, "GET", "/users/library", bob, nil, &lib)
		if lib.Total != 0 {
			t.Errorf("bob sees %d entries", lib.Total)
		}
		var e entryResp
		code := s.call(t, "DELETE", "/users/library/one-piece", bob, nil, &e)
		expectStatus(t, "bob deletes alice's entry", code, http.StatusNotFound, e.Error)
		if entry(t, "one-piece") == nil {
			t.Error("bob removed alice's entry")
		}
		if code, _ := add(t, bob, map[string]any{"manga_id": "one-piece", "current_chapter": 3}); code != http.StatusCreated {
			t.Errorf("bob cannot add a manga alice has: %d", code)
		}
		if e := entry(t, "one-piece"); e.CurrentChapter != 10 {
			t.Errorf("bob's add changed alice's progress: %+v", e)
		}
	})
	t.Run("TC-LIB-20 library endpoints need a token", func(t *testing.T) {
		for _, r := range []struct{ method, path string }{
			{"GET", "/users/library"}, {"POST", "/users/library"}, {"PUT", "/users/progress"}, {"DELETE", "/users/library/one-piece"},
		} {
			var e entryResp
			code := s.call(t, r.method, r.path, "", map[string]any{"manga_id": "one-piece", "current_chapter": 1}, &e)
			expectStatus(t, r.method+" "+r.path, code, http.StatusUnauthorized, e.Error)
		}
	})
}
