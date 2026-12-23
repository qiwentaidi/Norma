package harness

import (
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/permission"
	"github.com/Autumn-27/norma/tool"
)

// The hard total-token cap is checked at the turn boundary before the next model
// call. After a 120-token turn with MaxTotalTokens=100 the loop must stop with
// ReasonTokenBudgetExhausted and never issue the queued second request.
func TestMaxTotalTokensStopsBeforeNextRequest(t *testing.T) {
	m := &scriptedModel{turns: [][]llm.StreamEvent{
		usageToolTurn("c1", "Bash", `{"command":"echo hi"}`, 100, 20),
		usageTextTurn("must not be requested", 100, 20),
	}}
	in := QueryInput{
		Messages:       []llm.Message{llm.UserText("go")},
		Tools:          tool.NewRegistry(tool.NewBash()),
		PermissionMode: permission.ModeBypass,
		WorkingDir:     t.TempDir(),
		MaxTotalTokens: 100,
	}
	term := drain(t, in, QueryDeps{CallModel: m.call})
	if term.Reason != ReasonTokenBudgetExhausted {
		t.Fatalf("reason=%v, want %v", term.Reason, ReasonTokenBudgetExhausted)
	}
	if m.calls != 1 {
		t.Fatalf("model calls=%d, want 1 (budget must stop before the next request)", m.calls)
	}
	if term.Usage.InputTokens != 100 || term.Usage.OutputTokens != 20 {
		t.Fatalf("usage=%+v", term.Usage)
	}
}

// Settlement still runs after the hard budget hit, on the live loop, and the run
// finishes with the original budget reason rather than "completed".
func TestMaxTotalTokensRunsSettlement(t *testing.T) {
	m := &scriptedModel{turns: [][]llm.StreamEvent{
		usageToolTurn("c1", "Bash", `{"command":"echo hi"}`, 80, 30),
		usageTextTurn("checkpoint written", 10, 5),
	}}
	in := QueryInput{
		Messages:       []llm.Message{llm.UserText("go")},
		Tools:          tool.NewRegistry(tool.NewBash()),
		PermissionMode: permission.ModeBypass,
		WorkingDir:     t.TempDir(),
		MaxTotalTokens: 100,
		Settlement: &Settlement{
			Prompt:        "write what you found",
			MaxTurns:      2,
			DisabledTools: []string{"Bash"},
		},
	}
	term := drain(t, in, QueryDeps{CallModel: m.call})
	if term.Reason != ReasonTokenBudgetExhausted {
		t.Fatalf("reason=%v, want %v", term.Reason, ReasonTokenBudgetExhausted)
	}
	if m.calls != 2 {
		t.Fatalf("model calls=%d, want 2 (turn 1 + one settlement turn)", m.calls)
	}
	if !strings.Contains(term.Messages[len(term.Messages)-2].Text(), "write what you found") {
		t.Fatalf("settlement prompt missing: %+v", term.Messages)
	}
}

// The Settlement prompt can be chosen per reason, including the new one.
func TestMaxTotalTokensSettlementPromptByReason(t *testing.T) {
	m := &scriptedModel{turns: [][]llm.StreamEvent{
		usageToolTurn("c1", "Bash", `{"command":"echo hi"}`, 80, 30),
		usageTextTurn("checkpoint written", 10, 5),
	}}
	in := QueryInput{
		Messages:       []llm.Message{llm.UserText("go")},
		Tools:          tool.NewRegistry(tool.NewBash()),
		PermissionMode: permission.ModeBypass,
		WorkingDir:     t.TempDir(),
		MaxTotalTokens: 100,
		Settlement: &Settlement{
			Prompt: "base wrap-up",
			PromptByReason: map[TerminalReason]string{
				ReasonTokenBudgetExhausted: "token budget hit: checkpoint now",
			},
			MaxTurns: 2,
		},
	}
	term := drain(t, in, QueryDeps{CallModel: m.call})
	found := false
	for _, msg := range term.Messages {
		if strings.Contains(msg.Text(), "token budget hit: checkpoint now") {
			found = true
		}
	}
	if !found {
		t.Fatalf("reason-specific settlement prompt not used: %+v", term.Messages)
	}
}

// Without a configured cap the same 120-token turn continues normally.
func TestMaxTotalTokensZeroIsOff(t *testing.T) {
	m := &scriptedModel{turns: [][]llm.StreamEvent{
		usageToolTurn("c1", "Bash", `{"command":"echo hi"}`, 100, 20),
		usageTextTurn("done", 100, 20),
	}}
	in := QueryInput{
		Messages:       []llm.Message{llm.UserText("go")},
		Tools:          tool.NewRegistry(tool.NewBash()),
		PermissionMode: permission.ModeBypass,
		WorkingDir:     t.TempDir(),
	}
	term := drain(t, in, QueryDeps{CallModel: m.call})
	if term.Reason != ReasonCompleted || m.calls != 2 {
		t.Fatalf("reason=%v calls=%d, want completed with 2 requests", term.Reason, m.calls)
	}
}
