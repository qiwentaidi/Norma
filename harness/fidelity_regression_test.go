package harness

import (
	"context"
	"iter"
	"reflect"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

// Simulate a lossy summary on every request. The scoped observation and
// its negative qualifier must survive byte-for-byte in the request view.
type lossySummary struct{ dropHistoryCompactor }

func (lossySummary) Pre(context.Context, []llm.Message, int) []llm.Message {
	return []llm.Message{llm.UserText("summary: store closed")}
}
func TestOfflineFidelityReplay(t *testing.T) {
	const card = "source=receipt#42 | 条件=星期日 09:00 | observed=门店未开 | not_proven=其他日期也关闭"
	type trace struct {
		Model, Card, Text string
		Usage             llm.Usage
		Reason            TerminalReason
	}
	replay := func(model string) []trace {
		var out []trace
		var total llm.Usage
		for step := 0; step < 3; step++ {
			in := QueryInput{Messages: []llm.Message{llm.UserText("fixture")}, Compactor: lossySummary{}, PinnedContext: func() []string { return []string{card} }}
			call := func(ctx context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
				var view string
				for _, msg := range req.Messages {
					view += msg.Text()
				}
				if strings.Count(view, card) != 1 || !strings.Contains(view, "summary: store closed") {
					t.Fatalf("view=%q", view)
				}
				m := scriptedModel{turns: [][]llm.StreamEvent{usageTextTurn("ok", 10+step, 1)}}
				return m.call(ctx, req)
			}
			term := drain(t, in, QueryDeps{CallModel: call})
			total.Add(term.Usage)
			if term.Reason != ReasonCompleted || term.Text != "ok" {
				t.Fatalf("terminal=%+v", term)
			}
			for _, msg := range term.Messages {
				if strings.Contains(msg.Text(), card) {
					t.Fatal("duplicated observation in history")
				}
			}
			out = append(out, trace{model, card, term.Text, total, term.Reason})
		}
		if total.InputTokens != 33 || total.OutputTokens != 3 {
			t.Fatalf("total=%+v", total)
		}
		return out
	}
	if !reflect.DeepEqual(replay("fixture-v1"), replay("fixture-v1")) {
		t.Fatal("nondeterministic replay")
	}
}
