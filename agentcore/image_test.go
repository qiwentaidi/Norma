package agentcore

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Autumn-27/norma/harness"
	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/tool"
)

func TestPromptWithImagesSendsImageToOpenAIChat(t *testing.T) {
	var mu sync.Mutex
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		body = string(raw)
		mu.Unlock()
		w.Write([]byte(sse(
			`data: {"choices":[{"delta":{"content":"saw image"},"finish_reason":null}]}`, ``,
			`data: {"choices":[{"delta":{},"finish_reason":"stop"}]}`, ``,
			`data: [DONE]`, ``,
		)))
	}))
	defer srv.Close()
	prov, _ := llm.NewProvider(llm.Config{Format: llm.FormatOpenAI, BaseURL: srv.URL, APIKey: "k", Model: "m"})
	s := NewSession(Options{Provider: prov, SystemPrompt: []string{"hi"}, Tools: []tool.CoreTool{}})
	var text string
	for ev, err := range s.PromptWithImages(context.Background(), "describe", []string{"data:image/png;base64,AAAA"}) {
		if err != nil {
			t.Fatal(err)
		}
		if ev.Kind == harness.KindText {
			text += ev.Text
		}
	}
	if text != "saw image" {
		t.Fatalf("streamed text=%q", text)
	}
	mu.Lock()
	raw := body
	mu.Unlock()
	if !strings.Contains(raw, `"type":"text","text":"describe"`) {
		t.Fatalf("prompt text missing from request: %s", raw)
	}
	if !strings.Contains(raw, `"type":"image_url","image_url":{"url":"data:image/png;base64,AAAA"}`) {
		t.Fatalf("image content part missing from request: %s", raw)
	}
}
