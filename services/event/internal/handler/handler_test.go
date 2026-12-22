package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ticketbooking/pkg/db/dbtest"
	"ticketbooking/services/event/internal/store"
)

func TestCreateEvent(t *testing.T) {
	mux := http.NewServeMux()
	New(store.New(dbtest.New(t, "event", store.Migrations()))).Register(mux)

	body := `{"name":"Rock Night","venue":"City Arena","city":"Dhaka","category":"concert","starts_at":"2030-03-01T19:00:00Z","seats":[{"label":"A1","price":5000},{"label":"A2","price":5000}]}`
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/events", strings.NewReader(body)))
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"id":1`) {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}

	for _, bad := range []string{"{", `{"name":"x"}`} {
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/events", strings.NewReader(bad)))
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error"`) {
			t.Fatalf("%s: got %d %s", bad, w.Code, w.Body)
		}
	}
}

func TestGetEvent(t *testing.T) {
	mux := http.NewServeMux()
	New(store.New(dbtest.New(t, "event", store.Migrations()))).Register(mux)
	body := `{"name":"Rock Night","venue":"City Arena","city":"Dhaka","category":"concert","starts_at":"2030-03-01T19:00:00Z","seats":[{"label":"A1","price":5000},{"label":"A2","price":6000}]}`
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/events", strings.NewReader(body)))

	get := func(path, inm string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if inm != "" {
			r.Header.Set("If-None-Match", inm)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}

	w := get("/events/1", "")
	want := `{"id":1,"name":"Rock Night","venue":"City Arena","city":"Dhaka","category":"concert","starts_at":"2030-03-01T19:00:00Z","seats":[{"label":"A1","price":5000},{"label":"A2","price":6000}]}`
	if w.Code != http.StatusOK || w.Body.String() != want {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "public, s-maxage=60, stale-while-revalidate=300, stale-if-error=3600" {
		t.Errorf("Cache-Control: %q", cc)
	}
	etag := w.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}

	if w := get("/events/1", etag); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("matching ETag: got %d %q", w.Code, w.Body)
	}
	if w := get("/events/1", `"other"`); w.Code != http.StatusOK {
		t.Errorf("stale ETag: got %d", w.Code)
	}
	for _, path := range []string{"/events/999", "/events/abc"} {
		if w := get(path, ""); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"error"`) {
			t.Errorf("%s: got %d %s", path, w.Code, w.Body)
		}
	}
}
