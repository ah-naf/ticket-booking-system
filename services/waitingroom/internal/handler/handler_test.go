package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"ticketbooking/pkg/redis/redistest"
	"ticketbooking/services/waitingroom/internal/store"
)

func setup(t *testing.T) func(method, path, user string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	New(store.New(redistest.New(t))).Register(mux)
	return func(method, path, user string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		if user != "" {
			r.Header.Set("X-User-Id", user)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
}

func TestQueue(t *testing.T) {
	do := setup(t)
	check := func(method, path, user string, code int, body string) {
		t.Helper()
		w := do(method, path, user)
		if w.Code != code || !strings.Contains(w.Body.String(), body) {
			t.Fatalf("%s %s: got %d %s", method, path, w.Code, w.Body)
		}
	}
	check("GET", "/queue/1/status", "alice", 200, `{"state":"none"}`)
	check("POST", "/queue/1/join", "alice", 200, `{"state":"waiting","position":1}`)
	check("GET", "/queue/1/status", "alice", 200, `{"state":"waiting","position":1}`)
	check("POST", "/queue/1/join", "", 401, `"unauthorized"`)
	check("GET", "/queue/1/status", "", 401, `"unauthorized"`)
	check("POST", "/queue/1/join", strings.Repeat("x", 129), 401, `"unauthorized"`)
	for _, id := range []string{"abc", "0", "-1"} {
		check("POST", "/queue/"+id+"/join", "alice", 404, `"not_found"`)
	}
}

func TestOrderOf1000Joins(t *testing.T) {
	do := setup(t)
	for i := 1; i <= 1000; i++ {
		// Descending names, so a score tie would break the order.
		w := do("POST", "/queue/1/join", fmt.Sprintf("user-%04d", 1001-i))
		if want := fmt.Sprintf(`"position":%d}`, i); !strings.Contains(w.Body.String(), want) {
			t.Fatalf("join %d: got %s", i, w.Body)
		}
	}
}
