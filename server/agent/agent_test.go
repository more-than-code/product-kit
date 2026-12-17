package agent

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/jsjson"
	"github.com/more-than-code/product-kit/server/turns"
	"github.com/more-than-code/product-kit/server/uistream"
)

var update = flag.Bool("update", false, "rewrite the golden streams in testdata")

// script is a Model that plays one scripted step per call.
type script struct {
	steps    []func(ctx context.Context, req Request, w *uistream.Writer) (Step, error)
	requests []Request
	results  [][]Result
}

func (s *script) Stream(ctx context.Context, req Request, w *uistream.Writer) (Step, error) {
	s.requests = append(s.requests, req)
	return s.steps[req.Step](ctx, req, w)
}

func (s *script) AddResults(r []Result) { s.results = append(s.results, r) }

func text(id, t string) func(context.Context, Request, *uistream.Writer) (Step, error) {
	return func(_ context.Context, _ Request, w *uistream.Writer) (Step, error) {
		w.TextStart(id)
		w.TextDelta(id, t)
		w.TextEnd(id)
		return Step{Finish: uistream.FinishStop, Usage: Usage{InputTokens: 10, OutputTokens: 5}}, nil
	}
}

func calls(cs ...Call) func(context.Context, Request, *uistream.Writer) (Step, error) {
	return func(_ context.Context, _ Request, w *uistream.Writer) (Step, error) {
		for _, c := range cs {
			w.Chunk(uistream.ToolInputStart{Type: "tool-input-start", ToolCallID: c.ID, ToolName: c.Name})
			in := c.Input
			if !json.Valid(in) {
				in, _ = json.Marshal(string(in))
			}
			w.Chunk(uistream.ToolInputAvailable{Type: "tool-input-available", ToolCallID: c.ID, ToolName: c.Name, Input: in})
		}
		return Step{Finish: uistream.FinishToolCalls, Calls: cs, Usage: Usage{InputTokens: 10, OutputTokens: 3}}, nil
	}
}

// slowText writes a word every 20 ms until ctx ends, then fails as a
// provider stream does when its request is cancelled. after, when set, runs
// after each word with the number written.
func slowText(id string, after func(n int)) func(context.Context, Request, *uistream.Writer) (Step, error) {
	return func(ctx context.Context, _ Request, w *uistream.Writer) (Step, error) {
		w.TextStart(id)
		for i := 0; ; i++ {
			select {
			case <-ctx.Done():
				return Step{Usage: Usage{InputTokens: 10, OutputTokens: 1}}, ctx.Err()
			case <-time.After(20 * time.Millisecond):
				w.TextDelta(id, strings.Repeat("x", 1+i%3)+" ")
				if after != nil {
					after(i + 1)
				}
			}
		}
	}
}

var add = Tool{
	Name:   "add",
	Schema: map[string]any{"type": "object"},
	Run: func(_ context.Context, in json.RawMessage) (any, error) {
		var v struct{ A, B int }
		if err := json.Unmarshal(in, &v); err != nil {
			return nil, err
		}
		return map[string]int{"sum": v.A + v.B}, nil
	},
}

func run(t *testing.T, ctx context.Context, m Model, tools []Tool, opt Options) (Outcome, string, *uistream.Writer) {
	t.Helper()
	rec := httptest.NewRecorder()
	w := uistream.New(rec)
	out := Run(ctx, m, tools, w, opt)
	return out, rec.Body.String(), w
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := "testdata/" + name
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("stream differs from %s\n--- got\n%s\n--- want\n%s", path, got, want)
	}
}

func TestToolTurn(t *testing.T) {
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "c1", Name: "add", Input: json.RawMessage(`{"a":1,"b":2}`)}),
		text("s1-0", "It is 3."),
	}}
	out, got, _ := run(t, context.Background(), m, []Tool{add}, Options{})
	if out.End != EndFinish || out.Finish != uistream.FinishStop || out.Steps != 2 || out.UsagePartial {
		t.Fatalf("outcome = %+v", out)
	}
	if out.Usage.InputTokens != 20 || out.Usage.OutputTokens != 8 {
		t.Errorf("usage = %+v", out.Usage)
	}
	if len(m.results) != 1 || m.results[0][0].Output != `{"sum":3}` || m.results[0][0].IsError {
		t.Errorf("results = %+v", m.results)
	}
	if m.requests[0].Final || m.requests[1].Final || len(m.requests[1].Tools) != 1 {
		t.Errorf("requests = %+v", m.requests)
	}
	golden(t, "tool-turn.sse", got)
}

func TestToolsRunInOrderAndFailuresGoBack(t *testing.T) {
	var order []string
	rec := func(name string) Tool {
		return Tool{Name: name, Run: func(context.Context, json.RawMessage) (any, error) {
			order = append(order, name)
			if name == "b" {
				return nil, errors.New("b failed")
			}
			return name, nil
		}}
	}
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(
			Call{ID: "1", Name: "a", Input: json.RawMessage(`{}`)},
			Call{ID: "2", Name: "b", Input: json.RawMessage(`{}`)},
			Call{ID: "3", Name: "c", Input: json.RawMessage(`{}`)},
			Call{ID: "4", Name: "nope", Input: json.RawMessage(`{}`)},
			Call{ID: "5", Name: "a", Input: json.RawMessage(`{"x":`)},
		),
		text("t", "done"),
	}}
	_, got, _ := run(t, context.Background(), m, []Tool{rec("a"), rec("b"), rec("c")}, Options{})
	if strings.Join(order, ",") != "a,b,c" {
		t.Fatalf("order = %v", order)
	}
	r := m.results[0]
	if len(r) != 5 || r[0].IsError || !r[1].IsError || r[1].Output != "b failed" || r[2].IsError || !r[3].IsError || !r[4].IsError {
		t.Fatalf("results = %+v", r)
	}
	if !strings.HasPrefix(r[4].Output, "INVALID_JSON") {
		t.Errorf("cut-off input answered %q", r[4].Output)
	}
	for _, want := range []string{
		`{"type":"tool-output-error","toolCallId":"2","errorText":"b failed"}`,
		`{"type":"tool-output-error","toolCallId":"4","errorText":"unknown tool \"nope\""}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestFinalStepRunsNoTool(t *testing.T) {
	ran := false
	tool := Tool{Name: "t", Run: func(context.Context, json.RawMessage) (any, error) { ran = true; return nil, nil }}
	c := Call{ID: "1", Name: "t", Input: json.RawMessage(`{}`)}
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){calls(c), calls(c)}}
	out, got, _ := run(t, context.Background(), m, []Tool{tool}, Options{MaxSteps: 2})
	if !m.requests[1].Final || m.requests[0].Final {
		t.Fatalf("Final flags: %+v", m.requests)
	}
	if len(m.results) != 1 || out.End != EndFinish || out.Steps != 2 {
		t.Fatalf("outcome %+v, results %d", out, len(m.results))
	}
	if !ran || strings.Count(got, "tool-output-available") != 1 {
		t.Fatalf("the final step's call ran:\n%s", got)
	}
	if !strings.Contains(got, `{"type":"tool-output-error","toolCallId":"1","errorText":"not run: the turn ended"}`+"\n\ndata: {\"type\":\"finish-step\"}") {
		t.Fatalf("the unrun call's part was not closed:\n%s", got)
	}
}

func TestPauseContinues(t *testing.T) {
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		func(context.Context, Request, *uistream.Writer) (Step, error) { return Step{Continue: true}, nil },
		text("t", "ok"),
	}}
	out, _, _ := run(t, context.Background(), m, nil, Options{})
	if out.End != EndFinish || out.Steps != 2 || len(m.results) != 0 {
		t.Fatalf("outcome = %+v", out)
	}
}

func TestStopEndsTurnWithAbort(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "c1", Name: "add", Input: json.RawMessage(`{"a":1,"b":2}`)}),
		slowText("s1-0", func(n int) {
			if n == 2 {
				cancel(errors.New("stopped by the user"))
			}
		}),
	}}
	out, got, _ := run(t, ctx, m, []Tool{add}, Options{})
	if out.End != EndStopped || !out.UsagePartial || out.Err != nil {
		t.Fatalf("outcome = %+v", out)
	}
	if !strings.HasSuffix(got, "data: {\"type\":\"abort\",\"reason\":\"stopped\"}\n\ndata: [DONE]\n\n") {
		t.Fatalf("stream end:\n%s", got)
	}
	golden(t, "stopped.sse", got)
}

func TestNoToolRunsAfterStop(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	var ran []string
	tool := func(name string) Tool {
		return Tool{Name: name, Run: func(context.Context, json.RawMessage) (any, error) {
			ran = append(ran, name)
			cancel(errors.New("stop"))
			return "ok", nil
		}}
	}
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "1", Name: "a", Input: json.RawMessage(`{}`)}, Call{ID: "2", Name: "b", Input: json.RawMessage(`{}`)}),
	}}
	out, _, _ := run(t, ctx, m, []Tool{tool("a"), tool("b")}, Options{})
	if out.End != EndStopped || strings.Join(ran, ",") != "a" || out.UsagePartial {
		t.Fatalf("outcome %+v, ran %v", out, ran)
	}
}

func TestDeadlineEndsTurn(t *testing.T) {
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){slowText("t", nil)}}
	start := time.Now()
	out, got, _ := run(t, context.Background(), m, nil, Options{Deadline: 100 * time.Millisecond})
	if d := time.Since(start); d < 100*time.Millisecond || d > 2*time.Second {
		t.Fatalf("turn took %s", d)
	}
	if out.End != EndDeadline || !out.UsagePartial {
		t.Fatalf("outcome = %+v", out)
	}
	if !strings.HasSuffix(got, "data: {\"type\":\"abort\",\"reason\":\"deadline\"}\n\ndata: [DONE]\n\n") {
		t.Fatalf("stream end:\n%s", got)
	}
}

func TestModelErrorEndsTurn(t *testing.T) {
	boom := errors.New("provider said no: internal detail")
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		func(_ context.Context, _ Request, w *uistream.Writer) (Step, error) {
			w.TextStart("t1")
			w.TextDelta("t1", "Partial ")
			return Step{}, boom
		},
	}}
	out, got, _ := run(t, context.Background(), m, nil, Options{ErrorText: "An error occurred."})
	if out.End != EndError || !errors.Is(out.Err, boom) || !out.UsagePartial {
		t.Fatalf("outcome = %+v", out)
	}
	if strings.Contains(got, "internal detail") {
		t.Fatal("the cause reached the stream")
	}
	// Byte-identical to the TypeScript SDK's stream for this case.
	want, err := os.ReadFile("../uistream/testdata/ts77-error.sse")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("stream differs from ts77-error.sse\n--- got\n%s\n--- want\n%s", got, want)
	}
}

// A client that leaves does not end the turn: writes fail, the turn runs
// on, and every chunk is kept for storing.
func TestGoneClientKeepsTurn(t *testing.T) {
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "c1", Name: "add", Input: json.RawMessage(`{"a":1,"b":2}`)}),
		text("s1-0", "It is 3."),
	}}
	w := uistream.New(gone{httptest.NewRecorder()})
	out := Run(context.Background(), m, []Tool{add}, w, Options{})
	if out.End != EndFinish || len(m.results) != 1 || w.Err() == nil {
		t.Fatalf("outcome %+v, err %v", out, w.Err())
	}
	if n := len(w.Chunks()); n != 12 {
		t.Fatalf("kept %d chunks, want 12", n)
	}
}

type gone struct{ *httptest.ResponseRecorder }

func (gone) Write([]byte) (int, error) { return 0, fmt.Errorf("broken pipe") }

// Stop from another instance, through package turns, ends a running turn.
func TestStopThroughTurnsFromAnotherInstance(t *testing.T) {
	store := turns.NewMemoryStore()
	here := &turns.Registry{Store: store, Interval: 10 * time.Millisecond}
	there := &turns.Registry{Store: store}
	const id = "0d4b3a7e-1c2f-4e5a-9b8c-7d6e5f4a3b2c"
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		slowText("t", func(n int) {
			if n == 1 {
				_, _ = there.Stop(context.Background(), "u1", id)
			}
		}),
	}}
	ctx, done := here.Start(context.Background(), "u1", id)
	defer done()
	out, got, _ := run(t, ctx, m, nil, Options{})
	if out.End != EndStopped || !strings.HasSuffix(got, "data: {\"type\":\"abort\",\"reason\":\"stopped\"}\n\ndata: [DONE]\n\n") {
		t.Fatalf("outcome %+v\n%s", out, got)
	}
}

// A tool that panics fails as a call; the turn ends normally.
func TestToolPanicIsAFailedCall(t *testing.T) {
	boom := Tool{Name: "boom", Run: func(context.Context, json.RawMessage) (any, error) { panic("secret detail") }}
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "1", Name: "boom", Input: json.RawMessage(`{}`)}),
		text("t", "Sorry."),
	}}
	var tool string
	var value any
	var stack []byte
	out, got, _ := run(t, context.Background(), m, []Tool{boom}, Options{OnToolPanic: func(n string, v any, s []byte) {
		tool, value, stack = n, v, s
	}})
	if tool != "boom" || value != "secret detail" || !strings.Contains(string(stack), "agent_test.go") {
		t.Fatalf("OnToolPanic got %q, %v, %d stack bytes", tool, value, len(stack))
	}
	if out.End != EndFinish {
		t.Fatalf("outcome = %+v", out)
	}
	r := m.results[0][0]
	if !r.IsError || r.Output != ToolPanicText || strings.Contains(got, "secret detail") {
		t.Fatalf("result %+v\n%s", r, got)
	}
	if !strings.HasSuffix(got, "data: [DONE]\n\n") {
		t.Fatalf("stream end:\n%s", got)
	}
}

func TestCallsListEachModelCall(t *testing.T) {
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		func(ctx context.Context, req Request, w *uistream.Writer) (Step, error) {
			w.ReasoningStart("r")
			w.ReasoningDelta("r", "think")
			w.ReasoningEnd("r")
			w.Chunk(uistream.ToolInputDelta{Type: "tool-input-delta", ToolCallID: "c1", InputTextDelta: `{"a":1,"b":2}`})
			st, err := calls(Call{ID: "c1", Name: "add", Input: json.RawMessage(`{"a":1,"b":2}`)})(ctx, req, w)
			st.Model = "claude-sonnet-5-5"
			st.Usage.CacheWriteTokens, st.Usage.CacheWrite1hTokens = 7, 2
			return st, err
		},
		text("s1-0", "It is 3."),
	}}
	out, _, _ := run(t, context.Background(), m, []Tool{add}, Options{})
	want := []ModelCall{
		{Model: "claude-sonnet-5-5", Usage: Usage{InputTokens: 10, OutputTokens: 3, CacheWriteTokens: 7, CacheWrite1hTokens: 2}, Bytes: 5 + 13},
		{Usage: Usage{InputTokens: 10, OutputTokens: 5}, Bytes: 8},
	}
	if fmt.Sprint(out.Calls) != fmt.Sprint(want) {
		t.Fatalf("calls = %+v, want %+v", out.Calls, want)
	}
	if out.Usage.CacheWrite1hTokens != 2 || out.Usage.CacheWriteTokens != 7 {
		t.Errorf("usage = %+v", out.Usage)
	}
}

func TestCutOffCallIsMarked(t *testing.T) {
	boom := errors.New("cut")
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "c1", Name: "add", Input: json.RawMessage(`{"a":1,"b":2}`)}),
		func(_ context.Context, _ Request, w *uistream.Writer) (Step, error) {
			w.TextStart("t1")
			w.TextDelta("t1", "Partial ")
			return Step{Usage: Usage{InputTokens: 40}}, boom
		},
	}}
	out, _, _ := run(t, context.Background(), m, []Tool{add}, Options{})
	if out.End != EndError || len(out.Calls) != 2 {
		t.Fatalf("outcome = %+v", out)
	}
	if c := out.Calls[0]; c.CutOff {
		t.Errorf("finished call marked cut off: %+v", c)
	}
	if c := out.Calls[1]; !c.CutOff || c.Bytes != 8 || c.Usage.InputTokens != 40 {
		t.Errorf("cut-off call = %+v", c)
	}
}

// ModelOutput changes what the model gets; the stream keeps Run's result.
func TestModelOutputIsForTheModelOnly(t *testing.T) {
	var gotCall Call
	var gotOut any
	note := Tool{Name: "note", Schema: map[string]any{"type": "object"},
		Run: func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"text": "<b>hi</b> & bye"}, nil
		},
		ModelOutput: func(c Call, output any) string {
			gotCall, gotOut = c, output
			return "<data source=\"tool:note\">" + output.(map[string]string)["text"] + "</data>"
		},
	}
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "c1", Name: "note", Input: json.RawMessage(`{"q":1}`)}),
		text("t", "Done."),
	}}
	out, got, _ := run(t, context.Background(), m, []Tool{note}, Options{})
	if out.End != EndFinish {
		t.Fatalf("outcome = %+v", out)
	}
	if gotCall.ID != "c1" || gotCall.Name != "note" || string(gotCall.Input) != `{"q":1}` || gotOut.(map[string]string)["text"] != "<b>hi</b> & bye" {
		t.Errorf("ModelOutput got %+v, %v", gotCall, gotOut)
	}
	r := m.results[0][0]
	if r.IsError || r.CallID != "c1" || r.Output != `<data source="tool:note"><b>hi</b> & bye</data>` {
		t.Errorf("result = %+v", r)
	}
	want := `{"type":"tool-output-available","toolCallId":"c1","output":{"text":"<b>hi</b> & bye"}}`
	if !strings.Contains(got, want) || strings.Contains(got, "tool:note") {
		t.Errorf("stream:\n%s", got)
	}
}

// A ModelOutput that panics fails the call, as a Run panic does.
func TestModelOutputPanicIsAFailedCall(t *testing.T) {
	bad := Tool{Name: "bad",
		Run:         func(context.Context, json.RawMessage) (any, error) { return 1, nil },
		ModelOutput: func(Call, any) string { panic("secret detail") },
	}
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "1", Name: "bad", Input: json.RawMessage(`{}`)}),
		text("t", "Sorry."),
	}}
	var tool string
	var value any
	out, got, _ := run(t, context.Background(), m, []Tool{bad}, Options{OnToolPanic: func(n string, v any, _ []byte) { tool, value = n, v }})
	if out.End != EndFinish || tool != "bad" || value != "secret detail" {
		t.Fatalf("outcome %+v, panic %q %v", out, tool, value)
	}
	r := m.results[0][0]
	if !r.IsError || r.Output != ToolPanicText || strings.Contains(got, "secret detail") || strings.Contains(got, "tool-output-available") {
		t.Fatalf("result %+v\n%s", r, got)
	}
	if !strings.Contains(got, `"tool-output-error","toolCallId":"1","errorText":"the tool failed"`) {
		t.Fatalf("stream:\n%s", got)
	}
}

func TestMessageIDOnStart(t *testing.T) {
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){text("t", "Hi.")}}
	_, got, _ := run(t, context.Background(), m, nil, Options{MessageID: "msg_1"})
	if !strings.HasPrefix(got, `data: {"type":"start","messageId":"msg_1"}`+"\n\n") {
		t.Fatalf("stream start:\n%s", got)
	}
	m = &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){text("t", "Hi.")}}
	_, got, _ = run(t, context.Background(), m, nil, Options{})
	if !strings.HasPrefix(got, `data: {"type":"start"}`+"\n\n") {
		t.Fatalf("stream start without id:\n%s", got)
	}
}

// ModelOutput is not called for a failed call: the model gets the error.
func TestModelOutputSkippedOnRunError(t *testing.T) {
	called := false
	failing := Tool{Name: "fails",
		Run:         func(context.Context, json.RawMessage) (any, error) { return nil, errors.New("not found") },
		ModelOutput: func(Call, any) string { called = true; return "x" },
	}
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "1", Name: "fails", Input: json.RawMessage(`{}`)}),
		text("t", "Sorry."),
	}}
	run(t, context.Background(), m, []Tool{failing}, Options{})
	if r := m.results[0][0]; called || !r.IsError || r.Output != "not found" {
		t.Fatalf("called %v, result %+v", called, r)
	}
}

// Tool results are written as JSON.stringify writes them: <, > and & are not
// escaped, on the stream or for the model, and a jsjson.Object keeps its key
// order and its U+2028.
func TestToolOutputIsNotHTMLEscaped(t *testing.T) {
	gloss := Tool{Name: "gloss", Schema: map[string]any{"type": "object"},
		Run: func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"text": "a < b && c > d"}, nil
		},
	}
	ordered := Tool{Name: "ordered", Schema: map[string]any{"type": "object"},
		Run: func(context.Context, json.RawMessage) (any, error) {
			return jsjson.NewObject("z", "<i>\u2028", "a", 1), nil
		},
	}
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "c1", Name: "gloss", Input: json.RawMessage(`{}`)}, Call{ID: "c2", Name: "ordered", Input: json.RawMessage(`{}`)}),
		text("t", "Done."),
	}}
	out, got, _ := run(t, context.Background(), m, []Tool{gloss, ordered}, Options{})
	if out.End != EndFinish {
		t.Fatalf("outcome = %+v", out)
	}
	if r := m.results[0]; r[0].Output != `{"text":"a < b && c > d"}` || r[1].Output != "{\"z\":\"<i>\u2028\",\"a\":1}" {
		t.Errorf("results = %+v", r)
	}
	for _, want := range []string{
		`{"type":"tool-output-available","toolCallId":"c1","output":{"text":"a < b && c > d"}}`,
		"{\"type\":\"tool-output-available\",\"toolCallId\":\"c2\",\"output\":{\"z\":\"<i>\u2028\",\"a\":1}}",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("stream lacks %s:\n%s", want, got)
		}
	}
}

func TestEndsTurnAfterATool(t *testing.T) {
	var ran []string
	ask := Tool{
		Name: "ask",
		Run: func(_ context.Context, in json.RawMessage) (any, error) {
			ran = append(ran, "ask")
			return map[string]bool{"ok": string(in) != `{"bad":true}`}, nil
		},
		EndsTurn: func(output any) bool { return output.(map[string]bool)["ok"] },
	}
	other := Tool{Name: "other", Run: func(context.Context, json.RawMessage) (any, error) {
		ran = append(ran, "other")
		return "ok", nil
	}}
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "1", Name: "ask", Input: json.RawMessage(`{}`)}, Call{ID: "2", Name: "other", Input: json.RawMessage(`{}`)}),
		text("t", "never"),
	}}
	out, got, _ := run(t, context.Background(), m, []Tool{ask, other}, Options{})
	if out.End != EndFinish || out.Finish != uistream.FinishToolCalls || out.Steps != 1 || len(m.requests) != 1 {
		t.Fatalf("outcome %+v, requests %d", out, len(m.requests))
	}
	if strings.Join(ran, ",") != "ask,other" || len(m.results) != 1 || len(m.results[0]) != 2 {
		t.Fatalf("ran %v, results %+v", ran, m.results)
	}
	if !strings.HasSuffix(got, "data: {\"type\":\"finish-step\"}\n\ndata: {\"type\":\"finish\",\"finishReason\":\"tool-calls\"}\n\ndata: [DONE]\n\n") {
		t.Fatalf("stream end:\n%s", got)
	}
}

func TestEndsTurnNotAfterAFailedOrDecliningCall(t *testing.T) {
	asked := 0
	ask := Tool{
		Name: "ask",
		Run: func(_ context.Context, in json.RawMessage) (any, error) {
			if string(in) == `{"fail":true}` {
				return nil, errors.New("no")
			}
			return map[string]bool{"ok": false}, nil
		},
		EndsTurn: func(any) bool { asked++; return false },
	}
	panicky := Tool{
		Name:     "p",
		Run:      func(context.Context, json.RawMessage) (any, error) { return "ok", nil },
		EndsTurn: func(any) bool { panic("boom") },
	}
	var panics []string
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(
			Call{ID: "1", Name: "ask", Input: json.RawMessage(`{"fail":true}`)},
			Call{ID: "2", Name: "ask", Input: json.RawMessage(`{}`)},
			Call{ID: "3", Name: "p", Input: json.RawMessage(`{}`)},
		),
		text("t", "answered"),
	}}
	out, _, _ := run(t, context.Background(), m, []Tool{ask, panicky}, Options{
		OnToolPanic: func(tool string, _ any, _ []byte) { panics = append(panics, tool) },
	})
	if out.End != EndFinish || out.Finish != uistream.FinishStop || out.Steps != 2 {
		t.Fatalf("outcome = %+v", out)
	}
	if asked != 1 || strings.Join(panics, ",") != "p" {
		t.Fatalf("EndsTurn asked %d times, panics %v", asked, panics)
	}
}

func TestPrepareStepLocksToolsWithANote(t *testing.T) {
	failing := Tool{Name: "f", Run: func(context.Context, json.RawMessage) (any, error) { return nil, errors.New("refused") }}
	c := Call{ID: "x", Name: "f", Input: json.RawMessage(`{"a":1}`)}
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(c), calls(c), calls(c), text("t", "Sorry."),
	}}
	var seen []StepInfo
	out, got, _ := run(t, context.Background(), m, []Tool{failing}, Options{
		PrepareStep: func(s StepInfo) StepPlan {
			seen = append(seen, s)
			if len(s.Steps) >= 2 {
				last, prev := s.Steps[len(s.Steps)-1].Calls, s.Steps[len(s.Steps)-2].Calls
				if len(last) == 1 && len(prev) == 1 && last[0].Result.IsError && last[0].Result.Output == prev[0].Result.Output {
					return StepPlan{Final: true, Note: "Do not call f again."}
				}
			}
			return StepPlan{}
		},
	})
	if out.End != EndFinish || out.Steps != 3 || len(m.results) != 2 {
		t.Fatalf("outcome %+v, results %d", out, len(m.results))
	}
	r := m.requests
	if r[0].Final || r[1].Final || r[0].Note != "" || r[1].Note != "" || !r[2].Final || r[2].Note != "Do not call f again." {
		t.Fatalf("requests = %+v", r)
	}
	if len(seen) != 3 || seen[2].Step != 2 || len(seen[2].Steps) != 2 || seen[2].Steps[0].Calls[0].Call.ID != "x" || seen[2].Steps[0].Calls[0].Output != nil {
		t.Fatalf("PrepareStep saw %+v", seen)
	}
	if strings.Contains(got, "Do not call") {
		t.Fatal("the note reached the stream")
	}
}

func TestPrepareStepSeesOutputs(t *testing.T) {
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "1", Name: "add", Input: json.RawMessage(`{"a":1,"b":2}`)}),
		text("t", "3"),
	}}
	var got any
	run(t, context.Background(), m, []Tool{add}, Options{PrepareStep: func(s StepInfo) StepPlan {
		if s.Step == 1 {
			got = s.Steps[0].Calls[0].Output
		}
		return StepPlan{}
	}})
	if v, ok := got.(map[string]int); !ok || v["sum"] != 3 {
		t.Fatalf("output = %#v", got)
	}
}

func TestStepTimeoutEndsTurnAsDeadline(t *testing.T) {
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "c1", Name: "add", Input: json.RawMessage(`{"a":1,"b":2}`)}),
		slowText("t", nil),
	}}
	start := time.Now()
	out, got, _ := run(t, context.Background(), m, []Tool{add}, Options{StepTimeout: 150 * time.Millisecond})
	if d := time.Since(start); d < 150*time.Millisecond || d > 2*time.Second {
		t.Fatalf("turn took %s", d)
	}
	if out.End != EndDeadline || !errors.Is(out.Err, ErrStepTimeout) || !out.UsagePartial || out.Steps != 2 {
		t.Fatalf("outcome = %+v", out)
	}
	if !strings.Contains(got, `"delta":"x `) || !strings.HasSuffix(got, "data: {\"type\":\"abort\",\"reason\":\"deadline\"}\n\ndata: [DONE]\n\n") {
		t.Fatalf("stream:\n%s", got)
	}
}

func TestStepTimeoutCoversTheStepsTools(t *testing.T) {
	slow := Tool{Name: "slow", Run: func(ctx context.Context, _ json.RawMessage) (any, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	never := false
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "1", Name: "slow", Input: json.RawMessage(`{}`)}, Call{ID: "2", Name: "slow", Input: json.RawMessage(`{}`)}),
		func(context.Context, Request, *uistream.Writer) (Step, error) { never = true; return Step{}, nil },
	}}
	out, _, _ := run(t, context.Background(), m, []Tool{slow}, Options{StepTimeout: 50 * time.Millisecond})
	if out.End != EndDeadline || !errors.Is(out.Err, ErrStepTimeout) || never || len(m.results) != 0 {
		t.Fatalf("outcome %+v, next step ran %v", out, never)
	}
}

func TestStepTimeoutRestartsEachStep(t *testing.T) {
	pause := func(next func(context.Context, Request, *uistream.Writer) (Step, error)) func(context.Context, Request, *uistream.Writer) (Step, error) {
		return func(ctx context.Context, req Request, w *uistream.Writer) (Step, error) {
			select {
			case <-ctx.Done():
				return Step{}, ctx.Err()
			case <-time.After(60 * time.Millisecond):
			}
			return next(ctx, req, w)
		}
	}
	c := Call{ID: "1", Name: "add", Input: json.RawMessage(`{"a":1,"b":2}`)}
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		pause(calls(c)), pause(calls(c)), pause(text("t", "3")),
	}}
	out, _, _ := run(t, context.Background(), m, []Tool{add}, Options{StepTimeout: 150 * time.Millisecond})
	if out.End != EndFinish || out.Err != nil || out.Steps != 3 {
		t.Fatalf("outcome = %+v", out)
	}
}

func TestStopUnderStepTimeoutIsAStop(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		slowText("t", func(n int) {
			if n == 2 {
				cancel(errors.New("stopped by the user"))
			}
		}),
	}}
	out, _, _ := run(t, ctx, m, nil, Options{StepTimeout: time.Minute})
	if out.End != EndStopped || out.Err != nil {
		t.Fatalf("outcome = %+v", out)
	}
}

// One slow call is the common case: the turn ends without AddResults or a
// next model call.
func TestStepTimeoutCoversAStepsOnlyTool(t *testing.T) {
	slow := Tool{Name: "slow", Run: func(ctx context.Context, _ json.RawMessage) (any, error) {
		<-ctx.Done()
		return "late", nil
	}}
	never := false
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(Call{ID: "1", Name: "slow", Input: json.RawMessage(`{}`)}),
		func(context.Context, Request, *uistream.Writer) (Step, error) { never = true; return Step{}, nil },
	}}
	out, got, _ := run(t, context.Background(), m, []Tool{slow}, Options{StepTimeout: 50 * time.Millisecond})
	if out.End != EndDeadline || !errors.Is(out.Err, ErrStepTimeout) || never || len(m.results) != 0 || out.Steps != 1 {
		t.Fatalf("outcome %+v, next step ran %v, results %d", out, never, len(m.results))
	}
	if !strings.HasSuffix(got, "data: {\"type\":\"abort\",\"reason\":\"deadline\"}\n\ndata: [DONE]\n\n") {
		t.Fatalf("stream end:\n%s", got)
	}
}

func TestPrepareStepGetsACopy(t *testing.T) {
	c := Call{ID: "1", Name: "add", Input: json.RawMessage(`{"a":1,"b":2}`)}
	m := &script{steps: []func(context.Context, Request, *uistream.Writer) (Step, error){
		calls(c), calls(c), text("t", "3"),
	}}
	var kept []StepRun
	run(t, context.Background(), m, []Tool{add}, Options{PrepareStep: func(s StepInfo) StepPlan {
		if s.Step == 1 {
			kept = s.Steps
			s.Steps[0] = StepRun{}
		}
		if s.Step == 2 && len(s.Steps[0].Calls) != 1 {
			t.Errorf("step 2 saw step 0 changed: %+v", s.Steps)
		}
		return StepPlan{}
	}})
	if len(kept) != 1 {
		t.Fatalf("kept %+v", kept)
	}
}
