package e2e

import (
	"net/http"
	"testing"
)

func TestAcceptanceAdmin(t *testing.T) {
	s := startWith(t, catalog)
	admin := s.adminToken(t)
	alice := s.register(t, "alice")

	t.Run("TC-ADMIN-01 a normal user cannot release chapters (403)", func(t *testing.T) {
		var m mangaResp
		code := s.call(t, "POST", "/manga/one-piece/release", alice, nil, &m)
		expectStatus(t, "user release", code, http.StatusForbidden, m.Error)
	})
	t.Run("TC-ADMIN-02 release without a token is 401", func(t *testing.T) {
		var m mangaResp
		code := s.call(t, "POST", "/manga/one-piece/release", "", nil, &m)
		expectStatus(t, "anonymous release", code, http.StatusUnauthorized, m.Error)
	})
	t.Run("TC-ADMIN-03 releasing an unknown manga is 404", func(t *testing.T) {
		var m mangaResp
		code := s.call(t, "POST", "/manga/nope/release", admin, nil, &m)
		expectStatus(t, "unknown manga", code, http.StatusNotFound, m.Error)
	})
	t.Run("TC-ADMIN-04 completed and cancelled series get no chapters (422)", func(t *testing.T) {
		for _, id := range []string{"death-note", "dead-tube"} {
			var m mangaResp
			code := s.call(t, "POST", "/manga/"+id+"/release", admin, nil, &m)
			expectStatus(t, id, code, http.StatusUnprocessableEntity, m.Error)
		}
	})
	t.Run("TC-ADMIN-05 release adds one chapter and is stored", func(t *testing.T) {
		var m mangaResp
		if code := s.call(t, "POST", "/manga/one-piece/release", admin, nil, &m); code != http.StatusOK || m.TotalChapters != 1101 {
			t.Fatalf("release: %d %+v", code, m)
		}
		m = mangaResp{}
		if s.call(t, "GET", "/manga/one-piece", "", nil, &m); m.TotalChapters != 1101 {
			t.Fatalf("not stored: %+v", m)
		}
		if code := s.call(t, "POST", "/manga/berserk/release", admin, nil, &m); code != http.StatusOK || m.TotalChapters != 375 {
			t.Errorf("hiatus release: %d %+v", code, m)
		}
	})
	t.Run("TC-ADMIN-06 a released chapter can be read", func(t *testing.T) {
		s.call(t, "POST", "/users/library", alice, map[string]any{"manga_id": "one-piece"}, nil)
		var e entryResp
		if code := s.call(t, "PUT", "/users/progress", alice, map[string]any{"manga_id": "one-piece", "current_chapter": 1101}, &e); code != http.StatusOK {
			t.Fatalf("read new chapter: %d %+v", code, e)
		}
	})
}
