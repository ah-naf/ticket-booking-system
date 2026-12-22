package handler

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"ticketbooking/pkg/service"
	"ticketbooking/services/event/internal/domain"
	"ticketbooking/services/event/internal/store"
)

type Handler struct{ store *store.Store }

func New(s *store.Store) *Handler { return &Handler{s} }

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /events", h.create)
	mux.HandleFunc("GET /events/{id}", h.get)
	mux.HandleFunc("PUT /events/{id}", h.update)
	// Internal: the gateway must never route /internal/**.
	mux.HandleFunc("GET /internal/events", h.list)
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

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		service.WriteError(w, http.StatusNotFound, "not_found", "event not found")
		return
	}
	e, err := h.store.Get(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	body, err := json.Marshal(e)
	if err != nil {
		service.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	etag := fmt.Sprintf(`"%x"`, sha256.Sum256(body))
	w.Header().Set("Cache-Control", "public, s-maxage=60, stale-while-revalidate=300, stale-if-error=3600")
	w.Header().Set("ETag", etag)
	if matches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(body)
}

func matches(header, etag string) bool {
	for _, t := range strings.Split(header, ",") {
		t = strings.TrimPrefix(strings.TrimSpace(t), "W/")
		if t == "*" || t == etag {
			return true
		}
	}
	return false
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		service.WriteError(w, http.StatusNotFound, "not_found", "event not found")
		return
	}
	var e domain.Event
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&e); err != nil {
		service.WriteError(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return
	}
	if e.Seats != nil {
		service.WriteError(w, http.StatusBadRequest, "seats_not_editable", "seat layout cannot be changed")
		return
	}
	if err := e.ValidateDetails(); err != nil {
		service.WriteError(w, http.StatusBadRequest, "invalid_event", err.Error())
		return
	}
	if err := h.store.Update(r.Context(), id, e); err != nil {
		h.fail(w, r, err)
		return
	}
	updated, err := h.store.Get(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(updated)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) {
		service.WriteError(w, http.StatusNotFound, "not_found", "event not found")
		return
	}
	slog.ErrorContext(r.Context(), "event request", "err", err)
	service.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	afterID, limit := int64(0), 100
	q := r.URL.Query()
	if v := q.Get("after_id"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			service.WriteError(w, http.StatusBadRequest, "invalid_param", "after_id must be a non-negative integer")
			return
		}
		afterID = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			service.WriteError(w, http.StatusBadRequest, "invalid_param", "limit must be a positive integer")
			return
		}
		limit = min(n, 500)
	}
	items, more, err := h.store.List(r.Context(), afterID, limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var next *int64
	if more {
		next = &items[len(items)-1].ID
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"events": items, "next_after_id": next})
}
