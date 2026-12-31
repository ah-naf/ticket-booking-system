package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ticketbooking/pkg/service"
	"ticketbooking/services/search/internal/store"
)

type Handler struct {
	store *store.Store
}

func New(s *store.Store) *Handler {
	return &Handler{s}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /search", h.search)
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	p, err := parse(r.URL.RawQuery)
	if err != nil {
		service.WriteError(w, http.StatusBadRequest, "invalid_param", err.Error())
		return
	}

	events, err := h.store.Search(r.Context(), p)
	if err != nil {
		slog.ErrorContext(r.Context(), "search", "err", err)
		service.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, s-maxage=30")

	json.NewEncoder(w).Encode(map[string]any{"events": events})
}

func parse(rawQuery string) (p store.Params, err error) {
	v, err := url.ParseQuery(rawQuery)
	if err != nil {
		return p, errors.New("query string is malformed")
	}

	p.Q = strings.TrimSpace(v.Get("q"))
	p.City = v.Get("city")
	p.Category = v.Get("category")
	for name, value := range map[string]string{"q": p.Q, "city": p.City, "category": p.Category} {
		if utf8.RuneCountInString(value) > 100 {
			return p, errors.New(name + " must be at most 100 characters")
		}
	}

	for name, dst := range map[string]*time.Time{"from": &p.From, "to": &p.To} {
		if value := v.Get(name); value != "" {
			if *dst, err = time.Parse(time.RFC3339, value); err != nil {
				return p, errors.New(name + " must be an RFC 3339 time")
			}
		}
	}

	for name, dst := range map[string]**int{"min_price": &p.MinPrice, "max_price": &p.MaxPrice} {
		if value := v.Get(name); value != "" {
			n, err := strconv.ParseInt(value, 10, 32)
			if err != nil || n < 0 {
				return p, errors.New(name + " must be an integer from 0 to 2147483647")
			}
			price := int(n)
			*dst = &price
		}
	}

	p.Limit = 20
	if value := v.Get("limit"); value != "" {
		p.Limit, err = strconv.Atoi(value)
		if err != nil || p.Limit < 1 {
			return p, errors.New("limit must be a positive integer")
		}
		p.Limit = min(p.Limit, 50)
	}

	if value := v.Get("offset"); value != "" {
		p.Offset, err = strconv.Atoi(value)
		if err != nil || p.Offset < 0 {
			return p, errors.New("offset must be a non-negative integer")
		}
	}

	if p.Offset > 10000-p.Limit {
		return p, errors.New("offset plus limit must be at most 10000")
	}
	if !p.From.IsZero() && !p.To.IsZero() && p.From.After(p.To) {
		return p, errors.New("from must not be after to")
	}
	if p.MinPrice != nil && p.MaxPrice != nil && *p.MinPrice > *p.MaxPrice {
		return p, errors.New("min_price must not be above max_price")
	}

	return p, nil
}
