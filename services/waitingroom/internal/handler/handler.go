package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"ticketbooking/pkg/service"
	"ticketbooking/services/waitingroom/internal/store"
)

type Handler struct {
	store *store.Store
}

func New(s *store.Store) *Handler {
	return &Handler{s}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /queue/{event_id}/join", h.join)
	mux.HandleFunc("GET /queue/{event_id}/status", h.status)
}

func request(w http.ResponseWriter, r *http.Request) (eventID int64, userID string, ok bool) {
	userID = r.Header.Get("X-User-Id")
	if userID == "" || len(userID) > 128 {
		service.WriteError(w, http.StatusUnauthorized, "unauthorized", "missing X-User-Id header")
		return 0, "", false
	}

	eventID, err := strconv.ParseInt(r.PathValue("event_id"), 10, 64)
	if err != nil || eventID <= 0 {
		service.WriteError(w, http.StatusNotFound, "not_found", "event not found")
		return 0, "", false
	}

	return eventID, userID, true
}

func (h *Handler) join(w http.ResponseWriter, r *http.Request) {
	eventID, userID, ok := request(w, r)
	if !ok {
		return
	}

	position, err := h.store.Join(r.Context(), eventID, userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "queue request", "err", err)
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
		slog.ErrorContext(r.Context(), "queue request", "err", err)
		service.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}

	if !found {
		writeJSON(w, response{State: "none"})
		return
	}

	writeJSON(w, response{State: "waiting", Position: position})
}

func writeJSON(w http.ResponseWriter, resp response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(resp)
}

type response struct {
	State    string `json:"state"`
	Position int64  `json:"position,omitempty"`
}
