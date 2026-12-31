package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

const indexBody = `
{
  "settings": {
    "analysis": {
      "filter": {
        "autocomplete_filter": {
          "type": "edge_ngram",
          "min_gram": 2,
          "max_gram": 20
        }
      },
      "analyzer": {
        "edge_idx": {
          "type": "custom",
          "tokenizer": "standard",
          "filter": ["lowercase", "autocomplete_filter"]
        },
        "edge_search": {
          "type": "custom",
          "tokenizer": "standard",
          "filter": ["lowercase"]
        }
      }
    }
  },
  "aliases": { "events": {} },
  "mappings": {
    "properties": {
      "name": { "type": "text", "fields": {
        "edge": {
          "type": "text",
          "analyzer": "edge_idx",
          "search_analyzer": "edge_search"
        }
      } },
      "venue_name": { "type": "text" },
      "city": { "type": "keyword" },
      "category": { "type": "keyword" },
      "starts_at": { "type": "date" },
      "min_price": { "type": "integer" }
    }
  }
}
`

type Store struct {
	baseURL string
	http    *http.Client
}

type Doc struct {
	Name      string    `json:"name"`
	VenueName string    `json:"venue_name"`
	City      string    `json:"city"`
	Category  string    `json:"category"`
	StartsAt  time.Time `json:"starts_at"`
	MinPrice  int       `json:"min_price"`
}

func New(baseURL string) *Store {
	return &Store{
		baseURL: baseURL,
		http: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (s *Store) do(ctx context.Context, method, path string, body []byte) (status int, response []byte, err error) {
	req, err := http.NewRequestWithContext(ctx, method, s.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := s.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	response, err = io.ReadAll(
		io.LimitReader(resp.Body, 1<<20),
	)
	if err != nil {
		return resp.StatusCode, nil, err
	}

	return resp.StatusCode, response, nil
}

func (s *Store) Setup(ctx context.Context) error {
	status, _, err := s.do(ctx, http.MethodHead, "/_alias/events", nil)
	if err != nil {
		return err
	}

	if status == http.StatusOK {
		return nil
	}

	status, resp, err := s.do(ctx, http.MethodPut, "/events_v1", []byte(indexBody))
	if err != nil {
		return err
	}
	if status == http.StatusOK {
		return nil
	}
	if bytes.Contains(resp, []byte("resource_already_exists_exception")) {
		return nil
	}
	return fmt.Errorf("create events_v1: status %d: %s", status, resp)
}

func (s *Store) Upsert(ctx context.Context, id, version int64, d Doc) (applied bool, err error) {
	if id <= 0 || version <= 0 {
		return false, errors.New("event id and version must be positive")
	}

	body, err := json.Marshal(d)
	if err != nil {
		return false, err
	}

	path := "/events/_doc/" + strconv.FormatInt(id, 10) + "?version_type=external&version=" + strconv.FormatInt(version, 10)
	status, resp, err := s.do(ctx, http.MethodPut, path, body)
	if err != nil {
		return false, err
	}

	if status == http.StatusOK || status == http.StatusCreated {
		return true, nil
	}

	if status == http.StatusConflict {
		return false, nil
	}

	return false, fmt.Errorf("upsert event %d: status %d: %s", id, status, resp)
}

func (s *Store) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return errors.New("event id must be positive")
	}

	path := "/events/_doc/" + strconv.FormatInt(id, 10)
	status, resp, err := s.do(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}

	if status == http.StatusOK || status == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("delete event %d: status %d: %s", id, status, resp)
}
