package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type fallbackSearch struct{ primary, backup searchProvider }

func (p *fallbackSearch) Name() string { return p.primary.Name() + " / " + p.backup.Name() }
func (p *fallbackSearch) Search(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	// Reserve half the remaining call budget for a slow or unavailable primary.
	budget := 15 * time.Second
	if end, ok := ctx.Deadline(); ok {
		budget = time.Until(end) / 2
	}
	first, cancel := context.WithTimeout(ctx, budget)
	hits, err := p.primary.Search(first, query, limit)
	cancel()
	if err == nil {
		return hits, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	hits, second := p.backup.Search(ctx, query, limit)
	if second != nil {
		return nil, fmt.Errorf("%s: %w; %s: %w", p.primary.Name(), err, p.backup.Name(), second)
	}
	return hits, nil
}

type jsonSearch struct {
	backend, endpoint, key, engine string
	client                         *http.Client
}

func (p *jsonSearch) Name() string { return p.backend }

func newJSONSearch(backend string, cfg WebSearchConfig, client *http.Client) (searchProvider, error) {
	p := &jsonSearch{backend: backend, client: client}
	if backend == "cleversee" {
		p.endpoint = "https://cloud-iqs.aliyuncs.com/search/unified"
		p.key = strings.TrimSpace(cfg.CleverSeeAPIKey)
		if p.key == "" {
			return nil, fmt.Errorf("CleverSee API key required")
		}
		p.engine = firstNonEmpty(cfg.CleverSeeEngine, "CNLiteBasic")
		switch p.engine {
		case "CNLiteBasic", "CNAuto", "GlobalAdvanced":
		default:
			return nil, fmt.Errorf("invalid CleverSee engine")
		}
	} else {
		u, err := url.Parse(strings.TrimSpace(cfg.SearXNGBaseURL))
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, fmt.Errorf("invalid SearXNG base URL")
		}
		p.endpoint = strings.TrimSuffix(strings.TrimRight(u.String(), "/"), "/search") + "/search"
	}
	return p, nil
}
func (p *jsonSearch) Search(ctx context.Context, query string, limit int) ([]SearchResult, error) {
	limit = max(1, min(limit, 50))
	var req *http.Request
	var err error
	if p.backend == "cleversee" {
		if p.engine != "CNLiteBasic" {
			limit = min(limit, 10)
		}
		body, _ := json.Marshal(map[string]any{"query": query, "engineType": p.engine, "advancedParams": map[string]int{"numResults": limit}})
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Authorization", "Bearer "+p.key)
			req.Header.Set("Content-Type", "application/json")
		}
	} else {
		params := url.Values{"q": {query}, "format": {"json"}}
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, p.endpoint+"?"+params.Encode(), nil)
	}
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s HTTP %d", p.backend, resp.StatusCode)
	}
	type hit struct{ Title, Link, Snippet, URL, Content string }
	var payload struct{ PageItems, Results []hit }
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxFetchBytes)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", p.backend, err)
	}
	items := payload.PageItems
	if p.backend == "searxng" {
		items = payload.Results
	}
	if items == nil {
		return nil, fmt.Errorf("%s: missing search results", p.backend)
	}
	var results []SearchResult
	for _, h := range items {
		link := firstNonEmpty(h.Link, h.URL)
		u, err := url.Parse(link)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
			continue
		}
		results = append(results, SearchResult{Title: h.Title, URL: link, Description: firstNonEmpty(h.Snippet, h.Content), Position: len(results) + 1})
		if len(results) >= limit {
			break
		}
	}
	return results, nil
}
