package harness

import (
	"github.com/Autumn-27/norma/llm"
	"testing"
)

func TestUsageLimitPreventsRetryAndSettlement(t *testing.T) {
	for _, reason := range []TerminalReason{ReasonTokenBudgetExhausted, ReasonCostBudgetExhausted, ReasonUsageUnavailable} {
		turn := usageTextTurn("partial", 8, 3)
		turn[2].StopReason = "max_tokens"
		m := scriptedModel{turns: [][]llm.StreamEvent{turn}}
		in := QueryInput{Messages: []llm.Message{llm.UserText("fixture")}, Settlement: &Settlement{Prompt: "finish"}, UsageLimit: func(delta llm.Usage) TerminalReason {
			if delta.InputTokens != 8 || delta.OutputTokens != 3 {
				t.Fatalf("delta=%+v", delta)
			}
			return reason
		}}
		term := drain(t, in, QueryDeps{CallModel: m.call})
		if term.Reason != reason || term.Text != "partial" || m.calls != 1 {
			t.Fatalf("terminal=%+v calls=%d", term, m.calls)
		}
	}
}
