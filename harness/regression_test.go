package harness

import (
	"github.com/Autumn-27/norma/llm"
	"testing"
)

// Exercise the public event stream without network access, credentials or tools.
func TestOfflineRunContract(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		usage      llm.Usage
	}{
		{"unicode", "你好，世界", llm.Usage{InputTokens: 120, OutputTokens: 8}},
		{"cache", "cached", llm.Usage{InputTokens: 120, OutputTokens: 8, CacheReadTokens: 40, CacheWriteTokens: 20}},
		{"unmetered", "ok", llm.Usage{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			turn := usageTextTurn(tc.text, tc.usage.InputTokens, tc.usage.OutputTokens)
			turn[0].Usage.CacheReadTokens = tc.usage.CacheReadTokens
			turn[0].Usage.CacheWriteTokens = tc.usage.CacheWriteTokens
			model := scriptedModel{turns: [][]llm.StreamEvent{turn}}
			var result *Terminal
			var metered llm.Usage
			for event, err := range Query(t.Context(), QueryInput{Messages: []llm.Message{llm.UserText("fixture")}}, QueryDeps{CallModel: model.call}) {
				if err != nil {
					t.Fatal(err)
				}
				if result != nil {
					t.Fatal("event after terminal")
				}
				switch event.Kind {
				case KindUsage:
					metered = *event.Usage
				case KindResult:
					result = event.Terminal
				}
			}
			if result == nil || result.Err != nil || result.Reason != ReasonCompleted || result.Text != tc.text || result.Usage != tc.usage || metered != tc.usage || model.calls != 1 {
				t.Fatalf("calls=%d metered=%+v terminal=%+v", model.calls, metered, result)
			}
		})
	}
}
