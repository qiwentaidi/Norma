package agentcore

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/harness"
	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/permission"
	"github.com/Autumn-27/norma/tool"
)

// Options.PinnedContext and Options.MaxTotalTokens must reach the harness loop.
// Turn 1 reports 15 tokens against a 10-token cap, so the loop stops before the
// second request; the pinned block must be present in that first request body.
func TestOptionsForwardPinnedContextAndMaxTotalTokens(t *testing.T) {
	var calls int
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if calls == 1 {
			w.Write([]byte(sse(
				`data: {"type":"message_start","message":{"usage":{"input_tokens":10,"output_tokens":0}}}`, ``,
				`data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"tu1","name":"Bash"}}`, ``,
				`data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"command\":\"echo hi\"}"}}`, ``,
				`data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":5}}`, ``,
				`data: {"type":"message_stop"}`, ``,
			)))
			return
		}
		w.Write([]byte(sse(
			`data: {"type":"content_block_start","index":0,"content_block":{"type":"text"}}`, ``,
			`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"must not be called"}}`, ``,
			`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}`, ``,
			`data: {"type":"message_stop"}`, ``,
		)))
	}))
	defer srv.Close()

	prov, _ := llm.NewProvider(llm.Config{Format: llm.FormatAnthropic, BaseURL: srv.URL, APIKey: "k", Model: "m"})
	s := NewSession(Options{
		Provider:       prov,
		SystemPrompt:   []string{"test"},
		Tools:          []tool.CoreTool{tool.NewBash()},
		PermissionMode: permission.ModeBypass,
		WorkingDir:     t.TempDir(),
		PinnedContext:  func() []string { return []string{"PINNED-FACT-42"} },
		MaxTotalTokens: 10,
	})
	var reason harness.TerminalReason
	for ev, err := range s.Prompt(context.Background(), "go") {
		if err != nil {
			t.Fatalf("prompt: %v", err)
		}
		if ev.Kind == harness.KindResult && ev.Terminal != nil {
			reason = ev.Terminal.Reason
		}
	}
	if calls != 1 {
		t.Fatalf("HTTP requests=%d, want 1 (MaxTotalTokens must stop the session before the next call)", calls)
	}
	if reason != harness.ReasonTokenBudgetExhausted {
		t.Fatalf("reason=%v, want %v", reason, harness.ReasonTokenBudgetExhausted)
	}
	if len(bodies) == 0 || !strings.Contains(bodies[0], "PINNED-FACT-42") {
		t.Fatalf("PinnedContext not forwarded into the request body")
	}
}
