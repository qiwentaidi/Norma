package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCleverSeeSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query, EngineType string
			AdvancedParams    struct{ NumResults int }
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Query != "茶" || body.EngineType != "CNLiteBasic" || body.AdvancedParams.NumResults != 1 || r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("wrong request")
		}
		fmt.Fprint(w, `{"pageItems":[{"title":"A","link":"https://example.org","snippet":"hello"},{"link":"https://example.net"}]}`)
	}))
	defer server.Close()
	p, err := singleSearchProvider(WebSearchConfig{Backend: "cleversee", CleverSeeAPIKey: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	p.(*jsonSearch).endpoint = server.URL
	hits, err := p.Search(context.Background(), "茶", 1)
	if err != nil || len(hits) != 1 || hits[0].Description != "hello" || hits[0].Position != 1 {
		t.Fatal(hits, err)
	}
}

func TestWebSearchFallback(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/backup/search" {
			calls.Add(1)
			if r.Header.Get("Authorization") != "" || r.URL.Query().Get("format") != "json" {
				t.Error("invalid fallback request")
			}
			fmt.Fprint(w, `{"results":[{"title":"B","url":"https://example.org","content":"ok"}]}`)
			return
		}
		switch r.URL.Query().Get("q") {
		case "empty":
			fmt.Fprint(w, `{"results":[]}`)
		case "slow":
			<-r.Context().Done()
		default:
			w.WriteHeader(429)
		}
	}))
	defer server.Close()
	cfg := WebSearchConfig{Backend: "searxng", SearXNGBaseURL: server.URL}
	backup, err := singleSearchProvider(WebSearchConfig{Backend: "searxng", SearXNGBaseURL: server.URL + "/backup/search"})
	if err != nil {
		t.Fatal(err)
	}
	primary, err := singleSearchProvider(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p := fallbackSearch{primary, backup}
	for _, q := range []string{"rate", "slow"} {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		hits, err := p.Search(ctx, q, 2)
		cancel()
		if err != nil || len(hits) != 1 || hits[0].Description != "ok" {
			t.Fatal(hits, err)
		}
	}
	if hits, err := p.Search(context.Background(), "empty", 1); err != nil || len(hits) != 0 {
		t.Fatal(hits, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Search(ctx, "cancel", 1); err == nil || calls.Load() != 2 {
		t.Fatal(err, calls.Load())
	}
	cfg.Fallback = &WebSearchConfig{Backend: "cleversee"}
	if _, err := NewWebSearch(cfg); err == nil {
		t.Fatal("missing fallback key accepted")
	}
	cfg.Fallback.CleverSeeAPIKey = "key"
	if _, err := NewWebSearch(cfg); err != nil {
		t.Fatal(err)
	}
}
