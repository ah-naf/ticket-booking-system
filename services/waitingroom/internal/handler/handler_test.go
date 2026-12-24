package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"ticketbooking/pkg/queuetoken"
	"ticketbooking/pkg/redis"
	"ticketbooking/pkg/redis/redistest"
	"ticketbooking/services/waitingroom/internal/store"
	"ticketbooking/services/waitingroom/internal/worker"
	"time"
)

var secret = []byte("0123456789abcdef0123456789abcdef")

type env struct {
	store *store.Store
	redis *redis.Client
}

func setup(t *testing.T) (func(method, path, user string) *httptest.ResponseRecorder, env) {
	rdb := redistest.New(t)
	s := store.New(rdb)
	mux := http.NewServeMux()
	New(s, secret).Register(mux)
	return func(method, path, user string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		if user != "" {
			r.Header.Set("X-User-Id", user)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}, env{s, rdb}
}

func TestQueue(t *testing.T) {
	do, _ := setup(t)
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
	do, _ := setup(t)
	for i := 1; i <= 1000; i++ {
		// Descending names, so a score tie would break the order.
		w := do("POST", "/queue/1/join", fmt.Sprintf("user-%04d", 1001-i))
		if want := fmt.Sprintf(`"position":%d}`, i); !strings.Contains(w.Body.String(), want) {
			t.Fatalf("join %d: got %s", i, w.Body)
		}
	}
}

func TestAdmittedGetsToken(t *testing.T) {
	do, e := setup(t)
	ctx := context.Background()
	do("POST", "/queue/1/join", "alice")
	do("POST", "/queue/1/join", "bob")
	worker.New(e.store, 60).Tick(ctx) // admits one user

	read := func(method, path, user string) (body struct {
		State     string    `json:"state"`
		Position  int64     `json:"position"`
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}) {
		t.Helper()
		w := do(method, path, user)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: %d %v", method, path, w.Code, w.Header())
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}

	first := read("GET", "/queue/1/status", "alice")
	if first.State != "admitted" || time.Until(first.ExpiresAt) > 10*time.Minute {
		t.Fatalf("alice: %+v", first)
	}
	if user, err := queuetoken.Verify(secret, first.Token, 1, time.Now()); err != nil || user != "alice" {
		t.Fatalf("token: %q, %v", user, err)
	}
	if b := read("GET", "/queue/1/status", "bob"); b.State != "waiting" || b.Position != 1 || b.Token != "" {
		t.Fatalf("bob: %+v", b)
	}

	time.Sleep(1100 * time.Millisecond)
	if again := read("POST", "/queue/1/join", "alice"); again.State != "admitted" || again.ExpiresAt.After(first.ExpiresAt.Add(time.Second)) {
		t.Fatalf("join again: %+v", again)
	}
	if _, queued, _ := e.store.Position(ctx, 1, "alice"); queued {
		t.Fatal("alice queued again")
	}

	e.redis.PExpire(ctx, "admitted:1:alice", time.Millisecond)
	time.Sleep(10 * time.Millisecond)
	if b := read("GET", "/queue/1/status", "alice"); b.State != "none" || b.Token != "" {
		t.Fatalf("expired: %+v", b)
	}
}
