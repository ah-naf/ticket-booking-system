package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"ticketbooking/pkg/queuetoken"
	"ticketbooking/pkg/service"
	"ticketbooking/services/waitingroom/internal/store"
	"time"
)

type response struct {
	State     string     `json:"state"`
	Position  int64      `json:"position,omitempty"`
	Token     string     `json:"token,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type Handler struct {
	store  *store.Store
	secret []byte
}

func New(s *store.Store, secret []byte) *Handler {
	return &Handler{s, secret}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /queue/{event_id}/join", h.join)
	mux.HandleFunc("GET /queue/{event_id}/status", h.status)
	mux.HandleFunc("PUT /queue/{event_id}/config", h.config)
	mux.HandleFunc("GET /internal/queue/{event_id}/enabled", h.enabled)
}

func parseEventID(w http.ResponseWriter, r *http.Request) (eventID int64, ok bool) {
	eventID, err := strconv.ParseInt(r.PathValue("event_id"), 10, 64)
	if err != nil || eventID <= 0 {
		service.WriteError(w, http.StatusNotFound, "not_found", "event not found")
		return 0, false
	}

	return eventID, true
}

func request(w http.ResponseWriter, r *http.Request) (eventID int64, userID string, ok bool) {
	userID = r.Header.Get("X-User-Id")
	if userID == "" || len(userID) > 128 {
		service.WriteError(w, http.StatusUnauthorized, "unauthorized", "missing X-User-Id header")
		return 0, "", false
	}

	eventID, ok = parseEventID(w, r)
	if !ok {
		return 0, "", false
	}

	return eventID, userID, true
}

// writeIfAdmitted writes the admitted response with a new token if the user is admitted.
// It returns true if a response was written (admitted, or 500 on a store error), so the caller must stop.
// It returns false if the user is not admitted and nothing was written, so the caller continues.
func (h *Handler) writeIfAdmitted(w http.ResponseWriter, r *http.Request, eventID int64, userID string) bool {
	ttl, admitted, err := h.store.Admitted(r.Context(), eventID, userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "check admission failed", "event_id", eventID, "user_id", userID, "err", err)
		service.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return true
	}

	if !admitted {
		return false
	}

	expiresAt := time.Now().Add(ttl).UTC().Truncate(time.Second)
	token := queuetoken.Issue(h.secret, eventID, userID, expiresAt)
	writeJSON(w, response{State: "admitted", Token: token, ExpiresAt: &expiresAt})
	return true
}

func (h *Handler) join(w http.ResponseWriter, r *http.Request) {
	eventID, userID, ok := request(w, r)
	if !ok {
		return
	}

	enabled, err := h.store.Enabled(r.Context(), eventID)
	if err != nil {
		slog.ErrorContext(r.Context(), "waiting room check failed", "event_id", eventID, "err", err)
		service.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}

	if !enabled {
		service.WriteError(w, http.StatusConflict, "queue_not_enabled", "waiting room is not enabled for this event")
		return
	}

	if h.writeIfAdmitted(w, r, eventID, userID) {
		return
	}

	position, err := h.store.Join(r.Context(), eventID, userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "join queue failed", "err", err)
		service.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}

	writeJSON(w, response{State: "waiting", Position: position})
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	eventID, userID, ok := request(w, r)
	if !ok {
		return
	}

	position, found, err := h.store.Position(r.Context(), eventID, userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "get queue position failed", "err", err)
		service.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}

	if !found {
		if !h.writeIfAdmitted(w, r, eventID, userID) {
			writeJSON(w, response{State: "none"})
		}
		return
	}

	writeJSON(w, response{State: "waiting", Position: position})
}

func (h *Handler) config(w http.ResponseWriter, r *http.Request) {
	eventID, ok := parseEventID(w, r)
	if !ok {
		return
	}

	var body struct {
		Enabled       *bool `json:"enabled"`
		RatePerMinute int   `json:"rate_per_minute"`
	}

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
		service.WriteError(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return
	}

	if body.Enabled == nil || (*body.Enabled && (body.RatePerMinute < 1 || body.RatePerMinute > 100000)) {
		service.WriteError(w, http.StatusBadRequest, "invalid_config", "config provided is not valid")
		return
	}

	var err error
	if *body.Enabled {
		err = h.store.Enable(r.Context(), eventID, body.RatePerMinute)
	} else {
		err = h.store.Disable(r.Context(), eventID)
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "save waiting room config failed", "event_id", eventID, "err", err)
		service.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) enabled(w http.ResponseWriter, r *http.Request) {
	eventID, ok := parseEventID(w, r)
	if !ok {
		return
	}

	enabled, err := h.store.Enabled(r.Context(), eventID)
	if err != nil {
		slog.ErrorContext(r.Context(), "check waiting room enabled failed", "event_id", eventID, "err", err)
		service.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}

	writeJSON(w, map[string]bool{"enabled": enabled})
}

func writeJSON(w http.ResponseWriter, resp any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(resp)
}
