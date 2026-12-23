package harness

import (
	"context"
	"iter"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
	"github.com/Autumn-27/norma/permission"
	"github.com/Autumn-27/norma/tool"
)

// pinnedRequests returns a CallModel that records each request's messages and
// delegates to the scripted model.
func pinnedRequests(m *scriptedModel, reqs *[][]llm.Message) func(context.Context, llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(ctx context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
		*reqs = append(*reqs, append([]llm.Message(nil), req.Messages...))
		return m.call(ctx, req)
	}
}

func TestPinnedContextProjectedOnEveryRequest(t *testing.T) {
	m := &scriptedModel{turns: [][]llm.StreamEvent{
		toolTurn("c1", "Bash", `{"command":"echo hi"}`),
		textTurn("done"),
	}}
	var reqs [][]llm.Message
	calls := 0
	in := QueryInput{
		Messages:       []llm.Message{llm.UserText("go")},
		Tools:          tool.NewRegistry(tool.NewBash()),
		PermissionMode: permission.ModeBypass,
		WorkingDir:     t.TempDir(),
		SystemReminder: "<system-reminder>date</system-reminder>",
		PinnedContext: func() []string {
			calls++
			return []string{"goal: prove X", "   ", "fact #7: GET /a -> 403 for anonymous"}
		},
	}
	term := drain(t, in, QueryDeps{CallModel: pinnedRequests(m, &reqs)})
	if term.Reason != ReasonCompleted {
		t.Fatalf("reason=%v", term.Reason)
	}
	if calls != 2 || len(reqs) != 2 {
		t.Fatalf("want pinned evaluated once per request (2), calls=%d requests=%d", calls, len(reqs))
	}
	for i, msgs := range reqs {
		if len(msgs) < 2 {
			t.Fatalf("request %d: len=%d", i, len(msgs))
		}
		if !strings.Contains(msgs[0].Text(), "<system-reminder>") {
			t.Fatalf("request %d: SystemReminder is no longer first: %q", i, msgs[0].Text())
		}
		if !strings.Contains(msgs[1].Text(), "<pinned-context>") {
			t.Fatalf("request %d: pinned context not right after the reminder: %q", i, msgs[1].Text())
		}
		if !strings.Contains(msgs[1].Text(), "GET /a -> 403 for anonymous") {
			t.Fatalf("request %d: pinned block missing: %q", i, msgs[1].Text())
		}
	}
	for _, msg := range term.Messages {
		if strings.Contains(msg.Text(), "<pinned-context>") {
			t.Fatal("pinned context leaked into conversation history")
		}
	}
}

// dropHistoryCompactor is a hostile-but-legal context manager: it replaces the
// whole history with nil. Pinned context must still reach the next request.
type dropHistoryCompactor struct{}

func (dropHistoryCompactor) Pre(_ context.Context, _ []llm.Message, _ int) []llm.Message {
	return nil
}
func (dropHistoryCompactor) Reactive(_ context.Context, msgs []llm.Message) ([]llm.Message, bool) {
	return msgs, false
}
func (dropHistoryCompactor) IsOverflow(error) bool { return false }

func TestPinnedContextSurvivesCompaction(t *testing.T) {
	m := &scriptedModel{turns: [][]llm.StreamEvent{textTurn("done")}}
	var reqs [][]llm.Message
	in := QueryInput{
		Messages:       []llm.Message{llm.UserText("go")},
		Tools:          tool.NewRegistry(),
		PermissionMode: permission.ModeBypass,
		Compactor:      dropHistoryCompactor{},
		PinnedContext:  func() []string { return []string{"fact #7: anon GET /a -> 403 (identity=anonymous)"} },
	}
	drain(t, in, QueryDeps{CallModel: pinnedRequests(m, &reqs)})
	if len(reqs) != 1 {
		t.Fatalf("requests=%d", len(reqs))
	}
	if got := reqs[0][0].Text(); !strings.Contains(got, "anon GET /a -> 403") {
		t.Fatalf("pinned context did not survive the compactor: %q", got)
	}
}

func TestPinnedContextEmptyBlocksAddNothing(t *testing.T) {
	m := &scriptedModel{turns: [][]llm.StreamEvent{textTurn("done")}}
	var reqs [][]llm.Message
	in := QueryInput{
		Messages:       []llm.Message{llm.UserText("go")},
		Tools:          tool.NewRegistry(),
		PermissionMode: permission.ModeBypass,
		PinnedContext:  func() []string { return []string{"", "   "} },
	}
	drain(t, in, QueryDeps{CallModel: pinnedRequests(m, &reqs)})
	if len(reqs) != 1 || len(reqs[0]) != 1 || reqs[0][0].Text() != "go" {
		t.Fatalf("empty pinned blocks changed the request: %+v", reqs)
	}
}
