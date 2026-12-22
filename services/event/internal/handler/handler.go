package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"ticketbooking/pkg/service"
	"ticketbooking/services/event/internal/domain"
	"ticketbooking/services/event/internal/store"
)

type Handler struct{ store *store.Store }

func New(s *store.Store) *Handler { return &Handler{s} }

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /events", h.create)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var e domain.Event
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&e); err != nil {
		service.WriteError(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return
	}
	if err := e.Validate(); err != nil {
		service.WriteError(w, http.StatusBadRequest, "invalid_event", err.Error())
		return
	}
	id, err := h.store.Create(r.Context(), e)
	if err != nil {
		slog.ErrorContext(r.Context(), "create event", "err", err)
		service.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]int64{"id": id})
}
