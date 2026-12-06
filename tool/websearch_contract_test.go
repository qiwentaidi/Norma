package tool

import (
	"strings"
	"testing"
)

func TestParseSearchQueries(t *testing.T) {
	cases := []struct {
		name    string
		in      []string
		max     int
		want    []string
		wantErr bool
	}{
		{"one", []string{"nginx 1.25"}, 10, []string{"nginx 1.25"}, false},
		{"dedupe", []string{" a ", "a", "b"}, 10, []string{"a", "b"}, false},
		{"empty list", nil, 10, nil, true},
		{"blank item", []string{"ok", "  "}, 10, nil, true},
		{"over bound", []string{"a", "b", "c"}, 2, nil, true},
		{"single-query bound", []string{"a", "b"}, 1, nil, true},
	}
	for _, tc := range cases {
		got, err := parseSearchQueries(tc.in, tc.max)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%s: want error, got %v", tc.name, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Fatalf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestMergeSearchResultsRoundRobin(t *testing.T) {
	perQuery := [][]SearchResult{
		{{Title: "a1", URL: "https://a/1"}, {Title: "a2", URL: "https://a/2"}},
		{{Title: "b1", URL: "https://b/1"}, {Title: "dup", URL: "https://a/1"}},
	}
	got, truncated, err := mergeSearchResults(perQuery, 10)
	if err != nil {
		t.Fatal(err)
	}
	if truncated {
		t.Fatal("nothing should be truncated under the cap")
	}
	want := []string{"https://a/1", "https://b/1", "https://a/2"}
	if len(got) != len(want) {
		t.Fatalf("got %d results, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].URL != want[i] {
			t.Fatalf("position %d: got %s want %s", i, got[i].URL, want[i])
		}
	}
}

func TestMergeSearchResultsCap(t *testing.T) {
	perQuery := [][]SearchResult{
		{{URL: "https://a/1"}, {URL: "https://a/2"}},
		{{URL: "https://b/1"}, {URL: "https://b/2"}},
	}
	got, truncated, err := mergeSearchResults(perQuery, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("cap not enforced: got %d", len(got))
	}
	if !truncated {
		t.Fatal("dropping sources must set truncated")
	}
}

func TestCapSummary(t *testing.T) {
	if got := capSummary("  a \n b  ", 10); got != "a b" {
		t.Fatalf("whitespace collapse: %q", got)
	}
	long := strings.Repeat("字", 20)
	got := capSummary(long, 8)
	if runes := []rune(got); len(runes) != 8 || runes[7] != '…' {
		t.Fatalf("cap: %q (runes=%d)", got, len([]rune(got)))
	}
	if got := capSummary("short", 80); got != "short" {
		t.Fatalf("under cap must be unchanged: %q", got)
	}
}

func TestFormatSearchOutputTruncatedNote(t *testing.T) {
	results := []SearchResult{{Title: "T", URL: "https://x/1", Description: "d"}}
	out := formatSearchOutput("ddgs", []string{"q1", "q2"}, results, true, 800)
	if !strings.Contains(out, `Search: "q1", "q2" via ddgs`) {
		t.Fatalf("header missing queries: %q", out)
	}
	if !strings.Contains(out, "(Showing the first 1 sources. Refine the query for more.)") {
		t.Fatalf("truncation note missing: %q", out)
	}
	if !strings.Contains(out, "Cite the relevant URLs") {
		t.Fatalf("citation instruction missing: %q", out)
	}
	empty := formatSearchOutput("ddgs", []string{"q"}, nil, false, 800)
	if !strings.Contains(empty, "No results found") {
		t.Fatalf("empty result copy: %q", empty)
	}
}
