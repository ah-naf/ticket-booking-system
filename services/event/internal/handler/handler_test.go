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
