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

type Summary struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	VenueName string    `json:"venue_name"`
	City      string    `json:"city"`
	StartsAt  time.Time `json:"starts_at"`
	MinPrice  int       `json:"min_price"`
}

type Params struct {
	Q, City, Category  string
	From, To           time.Time
	MinPrice, MaxPrice *int
	Limit, Offset      int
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

func (s *Store) Search(ctx context.Context, p Params) (events []Summary, err error) {
	filter := []map[string]any{}

	if p.City != "" {
		filter = append(filter, map[string]any{
			"term": map[string]any{
				"city": map[string]any{
					"value":            p.City,
					"case_insensitive": true,
				},
			},
		})
	}

	if p.Category != "" {
		filter = append(filter, map[string]any{
			"term": map[string]any{
				"category": map[string]any{
					"value":            p.Category,
					"case_insensitive": true,
				},
			},
		})
	}

	startsAt := map[string]any{}
	if !p.From.IsZero() {
		startsAt["gte"] = p.From.UTC().Format(time.RFC3339Nano)
	}
	if !p.To.IsZero() {
		startsAt["lte"] = p.To.UTC().Format(time.RFC3339Nano)
	}

	if len(startsAt) > 0 {
		filter = append(filter, map[string]any{
			"range": map[string]any{
				"starts_at": startsAt,
			},
		})
	}

	price := map[string]any{}
	if p.MinPrice != nil {
		price["gte"] = *p.MinPrice
	}
	if p.MaxPrice != nil {
		price["lte"] = *p.MaxPrice
	}

	if len(price) > 0 {
		filter = append(filter, map[string]any{
			"range": map[string]any{
				"min_price": price,
			},
		})
	}

	boolQuery := map[string]any{"filter": filter}
	sort := []map[string]any{{"starts_at": "asc"}, {"_id": "asc"}}

	if p.Q != "" {
		boolQuery["must"] = map[string]any{
			"bool": map[string]any{
				"minimum_should_match": 1,
				"should": []map[string]any{
					{"multi_match": map[string]any{
						"query":     p.Q,
						"fields":    []string{"name^3", "venue_name"},
						"fuzziness": "AUTO",
					}},
					{"match": map[string]any{
						"name.edge": map[string]any{"query": p.Q},
					}},
				},
			},
		}
		sort = append([]map[string]any{{"_score": "desc"}}, sort...)
	}

	body, err := json.Marshal(map[string]any{
		"query": map[string]any{"bool": boolQuery},
		"sort":  sort,
		"from":  p.Offset,
		"size":  p.Limit,
	})
	if err != nil {
		return nil, err
	}

	status, resp, err := s.do(ctx, http.MethodPost, "/events/_search", body)
	if err != nil {
		return nil, err
	}

	if status != http.StatusOK {
		return nil, fmt.Errorf("search: status %d: %s", status, resp)
	}

	var result struct {
		Hits struct {
			Hits []struct {
				ID     string  `json:"_id"`
				Source Summary `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("search: decode: %w", err)
	}

	events = []Summary{}
	for _, hit := range result.Hits.Hits {
		event := hit.Source
		event.ID, err = strconv.ParseInt(hit.ID, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("search: document id %q: %w", hit.ID, err)
		}
		events = append(events, event)
	}

	return events, nil
}
