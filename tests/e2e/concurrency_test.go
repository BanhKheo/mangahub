package e2e

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	gws "github.com/gorilla/websocket"

	"mangahub/pkg/models"
)

func TestAcceptanceConcurrency(t *testing.T) {
	s := startWith(t, catalog)

	t.Run("TC-CONC-01 20 users register at the same time", func(t *testing.T) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		seen := map[int64]bool{}
		for i := range 20 {
			wg.Go(func() {
				var out fullAuthResp
				code, err := s.do("POST", "/auth/register", "", map[string]string{"username": fmt.Sprintf("user%02d", i), "password": "secret123"}, &out)
				if err != nil || code != http.StatusCreated {
					t.Errorf("user%02d: %d %v %s", i, code, err, out.Error)
					return
				}
				mu.Lock()
				seen[out.User.ID] = true
				mu.Unlock()
			})
		}
		wg.Wait()
		if len(seen) != 20 {
			t.Errorf("%d distinct user ids, want 20", len(seen))
		}
	})
	t.Run("TC-CONC-02 the same username registered 10 times at once succeeds once", func(t *testing.T) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		codesSeen := map[int]int{}
		for range 10 {
			wg.Go(func() {
				code, err := s.do("POST", "/auth/register", "", map[string]string{"username": "racer", "password": "secret123"}, nil)
				if err != nil {
					t.Error(err)
				}
				mu.Lock()
				codesSeen[code]++
				mu.Unlock()
			})
		}
		wg.Wait()
		if codesSeen[http.StatusCreated] != 1 || codesSeen[http.StatusConflict] != 9 {
			t.Errorf("status codes %v, want one 201 and nine 409", codesSeen)
		}
	})
	t.Run("TC-CONC-03 50 parallel progress updates all succeed", func(t *testing.T) {
		tok := s.register(t, "busy")
		s.call(t, "POST", "/users/library", tok, map[string]any{"manga_id": "one-piece"}, nil)
		var wg sync.WaitGroup
		for i := range 50 {
			wg.Go(func() {
				var e entryResp
				code, err := s.do("PUT", "/users/progress", tok, map[string]any{"manga_id": "one-piece", "current_chapter": i + 1}, &e)
				if err != nil || code != http.StatusOK {
					t.Errorf("update %d: %d %v %s", i, code, err, e.Error)
				}
			})
		}
		wg.Wait()
		var lib libResp
		s.call(t, "GET", "/users/library", tok, nil, &lib)
		if len(lib.Items) != 1 || lib.Items[0].CurrentChapter < 1 || lib.Items[0].CurrentChapter > 50 {
			t.Errorf("final state %+v", lib.Items)
		}
	})
	t.Run("TC-CONC-04 100 parallel searches", func(t *testing.T) {
		var wg sync.WaitGroup
		for range 100 {
			wg.Go(func() {
				var p pageResp
				if code, err := s.do("GET", "/manga?q=e", "", nil, &p); err != nil || code != http.StatusOK || p.Total == 0 {
					t.Errorf("search: %d %v", code, err)
				}
			})
		}
		wg.Wait()
	})
	t.Run("TC-CONC-05 a message reaches 20 chat users", func(t *testing.T) {
		var conns []*gws.Conn
		for i := range 20 {
			c, _ := s.joinChat(t, s.register(t, fmt.Sprintf("chat%02d", i)), "one-piece")
			conns = append(conns, c)
		}
		conns[0].WriteJSON(models.ChatRequest{Type: models.ChatSend, Message: "hello all"})
		for i, c := range conns {
			if msg := readUntil(t, c, models.ChatSend); msg.Message != "hello all" {
				t.Fatalf("user %d: %+v", i, msg)
			}
		}
	})
}
