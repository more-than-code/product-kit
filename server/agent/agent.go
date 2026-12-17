// Package agent runs one chat turn: model calls in a loop, the tools they ask
// for, and every part written to a UI message stream (package uistream).
//
// The provider sits behind Model, so the loop does not know which one it
// runs; the kit's Anthropic adapter is in the separate module
// github.com/more-than-code/product-kit/server/llm. Prompts, tools, model
// choice and storing the turn are the product's.
//
// The rules the loop keeps:
//
//   - A client that goes away does not end a turn: Run takes a context that is
//     not the request's. Only Stop (a cancel of that context, see package
//     turns) and the deadline end it early.
//   - Stop and the deadline end the stream with an abort part, then [DONE].
//     No tool runs after Stop.
//   - The turn ends itself at Options.Deadline (780 s by default), before a
//     platform's 800 s cut, which a client would see as a bare end of stream.
//   - The last step may not call a tool, so a turn never ends on a tool call.
//   - The tool calls of one step run in order, not in parallel.
//   - A turn may also end after a tool (Tool.EndsTurn), when a step runs too
//     long (Options.StepTimeout), and the product may lock the tools for a
//     step and add a note for the model (Options.PrepareStep).
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"time"

	"github.com/more-than-code/product-kit/server/uistream"
)

// Defaults for Options.
const (
	DefaultMaxSteps  = 8
	DefaultDeadline  = 780 * time.Second
	DefaultErrorText = "The answer failed. Please try again."
)

// Tool is a tool the model may call, run by the product.
type Tool struct {
	Name        string
	Description string
	// Schema is the JSON Schema of the input, an object schema.
	Schema map[string]any
	// SchemaJSON, when set, is the input's JSON Schema as written, for a
	// Model to send in place of Schema with its keys in their order (a Go
	// map sorts them). It must be a JSON object schema. A Model that does
	// not read it sends Schema.
	SchemaJSON json.RawMessage
	// Run executes the call. Its result is encoded as JSON for the stream,
	// and for the model unless ModelOutput is set, without escaping <, > and
	// & (as JSON.stringify writes them). A result whose MarshalJSON writes
	// its own bytes, such as a jsjson.Object, keeps them as written. A returned error goes back to the model as an error
	// result, and its text is shown on the stream: keep it free of internal
	// detail. A panic is recovered and answered with ToolPanicText.
	Run func(ctx context.Context, input json.RawMessage) (any, error)
	// ModelOutput, when set, makes the text the model gets for a call whose
	// Run succeeded, from the call (id, name, input) and the Go value Run
	// returned (not a JSON round trip): for example the result cut down and
	// wrapped as untrusted data. The stream still gets Run's result as JSON.
	// Unset, the model gets that same JSON. The text is sent as is, even
	// when empty. It should not fail: a panic is recovered, told to
	// OnToolPanic, and the call fails with ToolPanicText.
	//
	// It applies to the calls of this turn only. A product that replays a
	// stored turn's tool results to the model on a later turn must call it
	// for each stored result itself, or the model sees them as streamed.
	ModelOutput func(c Call, output any) string
	// EndsTurn, when set, is asked after a call whose Run succeeded, with
	// the Go value Run returned. When it says true, the turn ends once the
	// step's other calls have run: no further model call (for example a
	// tool that puts a question to the person, who answers on the next
	// turn). The turn ends as EndFinish with the step's finish reason, and
	// the results still reach Model.AddResults. Unset, a call never ends
	// the turn. It should not fail: a panic is recovered, told to
	// OnToolPanic, and read as false.
	EndsTurn func(output any) bool
}

// Call is one tool call the model asked for in a step.
type Call struct {
	ID    string
	Name  string
	Input json.RawMessage
}

// Result is one tool call's result, sent back to the model.
type Result struct {
	CallID  string
	Output  string
	IsError bool
}

// Usage counts tokens across a turn.
type Usage struct {
	InputTokens      int64 `json:"inputTokens"`
	OutputTokens     int64 `json:"outputTokens"`
	CacheReadTokens  int64 `json:"cacheReadTokens"`
	CacheWriteTokens int64 `json:"cacheWriteTokens"`
	// CacheWrite1hTokens is the part of CacheWriteTokens written to the
	// 1-hour cache, which costs more; the rest went to the 5-minute cache.
	CacheWrite1hTokens int64 `json:"cacheWrite1hTokens,omitempty"`
	ReasoningTokens    int64 `json:"reasoningTokens"`
	WebSearches        int64 `json:"webSearches"`
}

func (u *Usage) add(o Usage) {
	u.InputTokens += o.InputTokens
	u.OutputTokens += o.OutputTokens
	u.CacheReadTokens += o.CacheReadTokens
	u.CacheWriteTokens += o.CacheWriteTokens
	u.CacheWrite1hTokens += o.CacheWrite1hTokens
	u.ReasoningTokens += o.ReasoningTokens
	u.WebSearches += o.WebSearches
}

// Step is what one model call returned.
type Step struct {
	// Calls are the tool calls to run, in order.
	Calls []Call
	// Finish is a uistream finish reason.
	Finish string
	// Continue means the provider paused (Anthropic's pause_turn) and the
	// loop calls it again without tool results.
	Continue bool
	Usage    Usage
	// Model is the model that answered, as the provider reported it (a
	// refusal fallback can answer from another model); empty when unknown.
	Model string
}

// Request is what one model call gets.
type Request struct {
	// Step numbers the call within the turn, from 0, for part ids.
	Step int
	// Tools are the tools on offer. They are the same on every step, so the
	// provider's prompt cache holds.
	Tools []Tool
	// Final is set on the turn's last step, or when PrepareStep locks the
	// tools: the model must answer without calling a tool (Anthropic:
	// tool_choice none).
	Final bool
	// Note, when set, is a system note from PrepareStep, given on this call
	// only, for the Model to add after the conversation (Anthropic: a
	// system message at the end of messages). The Model keeps it in its
	// conversation, so later calls do not edit the history; a note
	// PrepareStep returns again is added again. A Model that does not read
	// it sends no note.
	Note string
}

// Model is one provider's side of one turn. It keeps the conversation in
// the provider's own form, so a Model value serves one turn only.
type Model interface {
	// Stream runs one model call over the conversation so far, writes its
	// text, reasoning and tool-input parts to w, and appends the reply to
	// the conversation. When ctx ends mid-call, Stream returns an error and
	// the usage counted so far.
	Stream(ctx context.Context, req Request, w *uistream.Writer) (Step, error)
	// AddResults appends the step's tool results to the conversation.
	AddResults(results []Result)
}

// Options bound a turn. The zero value takes the defaults.
type Options struct {
	// MaxSteps caps the model calls in a turn (DefaultMaxSteps when 0).
	MaxSteps int
	// Deadline ends the turn with an abort part (DefaultDeadline when 0).
	Deadline time.Duration
	// ErrorText is the error part's text when a model call fails
	// (DefaultErrorText when empty). The cause stays in Outcome.Err.
	ErrorText string
	// OnToolPanic, when set, is told of a tool whose Run panicked, with the
	// panic value and the stack, for the product's log. They never reach
	// the stream or the model.
	OnToolPanic func(tool string, value any, stack []byte)
	// MessageID, when set, is the start part's messageId, the id of the
	// assistant message the turn writes.
	MessageID string
	// StepTimeout, when above zero, bounds each step: its model call and
	// the tools it asks for. A step that runs longer ends the turn as the
	// deadline does (an abort part, what was written is kept), with End
	// EndDeadline and Err ErrStepTimeout. Zero means no bound beyond
	// Deadline.
	StepTimeout time.Duration
	// PrepareStep, when set, is called before each model call with the
	// turn's steps so far. Its StepPlan can lock the tools for that call
	// (Final, so the call answers and the turn ends) and give the model a
	// note (Request.Note), for example after the same tool failed twice.
	// The last step is final whatever it returns. It gets its own copy of
	// the steps so far. A panic in it is not recovered.
	PrepareStep func(StepInfo) StepPlan
}

// ErrStepTimeout is Outcome.Err when a step ran longer than
// Options.StepTimeout.
var ErrStepTimeout = errors.New("agent: a step ran longer than Options.StepTimeout")

// StepInfo is what PrepareStep is told before a model call.
type StepInfo struct {
	// Step numbers the coming call, from 0.
	Step int
	// Steps are the turn's earlier steps, in order.
	Steps []StepRun
}

// StepRun is one earlier step of the turn.
type StepRun struct {
	// Calls are the tool calls the step ran, in order, with their results.
	// A step that called no tool, or paused, has none.
	Calls []ToolRun
}

// ToolRun is one tool call of an earlier step and how it went.
type ToolRun struct {
	Call Call
	// Output is the Go value Run returned, nil when the call failed.
	Output any
	// Result is what the model got: the output's text, or the failure's
	// text with IsError.
	Result Result
}

// StepPlan is PrepareStep's answer. The zero value changes nothing.
type StepPlan struct {
	// Final locks the tools for this call: the model answers without one,
	// and the turn ends after it.
	Final bool
	// Note is a system note for this call only (Request.Note).
	Note string
}

// How a turn ended: Outcome.End.
const (
	EndFinish   = "finish"
	EndStopped  = "stopped"
	EndDeadline = "deadline"
	EndError    = "error"
)

// Outcome is how a turn ended, for storing it.
type Outcome struct {
	// End is EndFinish, EndStopped, EndDeadline or EndError.
	End string
	// Finish is the uistream finish reason when End is EndFinish.
	Finish string
	Steps  int
	Usage  Usage
	// UsagePartial is set when a model call was cut off (by Stop, the
	// deadline or an error) before the provider sent its final count, so
	// Usage under-counts that call's output.
	UsagePartial bool
	// Calls lists each model call of the turn in order, so the turn can be
	// priced call by call, as providers bill it. Their usage adds up to
	// Usage.
	Calls []ModelCall
	// Err is the model call's error when End is EndError, and
	// ErrStepTimeout when End is EndDeadline because a step ran longer
	// than Options.StepTimeout.
	Err      error
	Duration time.Duration
}

// ModelCall is one model call of a turn.
type ModelCall struct {
	// Model is Step.Model: the answering model, or empty when the Model
	// did not say.
	Model string
	Usage Usage
	// CutOff is set when the call ended by Stop, the deadline or an error,
	// so its output count is missing or short.
	CutOff bool
	// Bytes is the bytes of text, reasoning and tool input the call
	// streamed, from which a cut-off call's output can be estimated.
	// Reasoning the provider does not show (omitted thinking) is not in it.
	Bytes int64
}

// Run runs a turn to its end and writes it to w. ctx must not be the
// request's context (use context.WithoutCancel): a client that goes away
// does not end the turn. A cancel of ctx is a Stop, unless its cause is
// context.DeadlineExceeded, which reads as the deadline. The returned
// Outcome is always set, and w has been closed with [DONE].
func Run(ctx context.Context, m Model, tools []Tool, w *uistream.Writer, opt Options) Outcome {
	start := time.Now()
	if opt.MaxSteps <= 0 {
		opt.MaxSteps = DefaultMaxSteps
	}
	if opt.Deadline <= 0 {
		opt.Deadline = DefaultDeadline
	}
	if opt.ErrorText == "" {
		opt.ErrorText = DefaultErrorText
	}
	ctx, cancel := context.WithTimeout(ctx, opt.Deadline)
	defer cancel()
	byName := make(map[string]Tool, len(tools))
	for _, t := range tools {
		byName[t.Name] = t
	}

	var out Outcome
	end := func(kind string) Outcome {
		out.End = kind
		out.Duration = time.Since(start)
		return out
	}
	// interrupted ends the turn when ctx (the turn's, or a step's under it)
	// has ended: Stop, the deadline or the step timeout. It sets out.End and
	// closes the stream.
	interrupted := func(ctx context.Context) bool {
		if ctx.Err() == nil {
			return false
		}
		kind := EndStopped
		switch cause := context.Cause(ctx); {
		case errors.Is(cause, ErrStepTimeout):
			kind = EndDeadline
			out.Err = ErrStepTimeout
		case errors.Is(cause, context.DeadlineExceeded):
			kind = EndDeadline
		}
		out.End = kind
		w.Chunk(uistream.Abort{Type: "abort", Reason: kind})
		w.Done()
		return true
	}

	var done []StepRun
	w.Start(opt.MessageID)
	for step := 0; step < opt.MaxSteps; step++ {
		out.Steps = step + 1
		w.StartStep()
		req := Request{Step: step, Tools: tools, Final: step == opt.MaxSteps-1}
		if opt.PrepareStep != nil {
			plan := opt.PrepareStep(StepInfo{Step: step, Steps: slices.Clone(done)})
			req.Final = req.Final || plan.Final
			req.Note = plan.Note
		}
		run, ended := runStep(ctx, m, req, w, byName, opt, &out, interrupted)
		if ended {
			return end(out.End)
		}
		done = append(done, run)
	}
	// Reached only when the final step paused.
	out.Finish = uistream.FinishOther
	w.Finish(uistream.FinishOther, nil)
	w.Done()
	return end(EndFinish)
}

// runStep runs one model call and the tools it asks for, under the step
// timeout, adding to out. ended reports that the turn is over (out.End is
// set and the stream closed); otherwise run is the step, for PrepareStep.
func runStep(ctx context.Context, m Model, req Request, w *uistream.Writer, byName map[string]Tool, opt Options, out *Outcome, interrupted func(context.Context) bool) (run StepRun, ended bool) {
	if opt.StepTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, opt.StepTimeout, ErrStepTimeout)
		defer cancel()
	}
	finish := func(reason string) (StepRun, bool) {
		out.Finish = reason
		out.End = EndFinish
		w.FinishStep()
		w.Finish(reason, nil)
		w.Done()
		return StepRun{}, true
	}

	before := len(w.Chunks())
	res, err := m.Stream(ctx, req, w)
	out.Usage.add(res.Usage)
	out.Calls = append(out.Calls, ModelCall{Model: res.Model, Usage: res.Usage, CutOff: err != nil, Bytes: streamed(w.Chunks()[before:])})
	if err != nil {
		out.UsagePartial = true
	}
	if interrupted(ctx) {
		return StepRun{}, true
	}
	if err != nil {
		out.Err = err
		w.Error(opt.ErrorText)
		w.FinishStep()
		w.Finish(uistream.FinishError, nil)
		w.Done()
		out.End = EndError
		return StepRun{}, true
	}
	if res.Continue {
		w.FinishStep()
		return StepRun{}, false
	}
	if len(res.Calls) == 0 || req.Final {
		// A call on the final step is not run: its answer could not
		// reach the model. Its part is closed, so no client waits on it.
		for _, c := range res.Calls {
			w.Chunk(uistream.ToolOutputError{Type: "tool-output-error", ToolCallID: c.ID, ErrorText: "not run: the turn ended"})
		}
		return finish(res.Finish)
	}
	results := make([]Result, 0, len(res.Calls))
	endsTurn := false
	for _, c := range res.Calls {
		if interrupted(ctx) {
			return StepRun{}, true
		}
		tr := runTool(ctx, byName, c, w, opt.OnToolPanic)
		results = append(results, tr.Result)
		run.Calls = append(run.Calls, tr)
		if !tr.Result.IsError && endsTurnAfter(byName[c.Name], tr.Output, opt.OnToolPanic) {
			endsTurn = true
		}
	}
	// The step's last call may have run past the step timeout (or a Stop
	// came while it ran): the turn ends here, as between calls.
	if interrupted(ctx) {
		return StepRun{}, true
	}
	m.AddResults(results)
	if endsTurn {
		return finish(res.Finish)
	}
	w.FinishStep()
	return run, false
}

// endsTurnAfter asks a tool's EndsTurn, reading a panic as false.
func endsTurnAfter(t Tool, output any, onPanic func(string, any, []byte)) (ends bool) {
	if t.EndsTurn == nil {
		return false
	}
	defer func() {
		if p := recover(); p != nil {
			if onPanic != nil {
				onPanic(t.Name, p, debug.Stack())
			}
			ends = false
		}
	}()
	return t.EndsTurn(output)
}

// streamed counts the bytes of text, reasoning and tool input in chunks.
func streamed(chunks []any) int64 {
	var n int64
	for _, c := range chunks {
		switch c := c.(type) {
		case uistream.Delta:
			n += int64(len(c.Delta))
		case uistream.ToolInputDelta:
			n += int64(len(c.InputTextDelta))
		}
	}
	return n
}

// ToolPanicText is the result of a tool whose Run panicked. The panic value
// stays out of the stream and the model's view.
const ToolPanicText = "the tool failed"

func runTool(ctx context.Context, byName map[string]Tool, c Call, w *uistream.Writer, onPanic func(string, any, []byte)) ToolRun {
	fail := func(msg string) ToolRun {
		w.Chunk(uistream.ToolOutputError{Type: "tool-output-error", ToolCallID: c.ID, ErrorText: msg})
		return ToolRun{Call: c, Result: Result{CallID: c.ID, Output: msg, IsError: true}}
	}
	t, ok := byName[c.Name]
	if !ok {
		return fail(fmt.Sprintf("unknown tool %q", c.Name))
	}
	if !json.Valid(c.Input) {
		return fail("INVALID_JSON: the tool input was not complete JSON; call the tool again")
	}
	v, err, panicked := call(ctx, t, c.Input, onPanic)
	if panicked {
		return fail(ToolPanicText)
	}
	if err != nil {
		return fail(err.Error())
	}
	b, err := marshal(v)
	if err != nil {
		return fail("tool output could not be encoded")
	}
	text := string(b)
	if t.ModelOutput != nil {
		mt, done := modelOutput(t, c, v, onPanic)
		if !done {
			return fail(ToolPanicText)
		}
		text = mt
	}
	w.Chunk(uistream.ToolOutputAvailable{Type: "tool-output-available", ToolCallID: c.ID, Output: json.RawMessage(b)})
	return ToolRun{Call: c, Output: v, Result: Result{CallID: c.ID, Output: text}}
}

// modelOutput runs a tool's ModelOutput, turning a panic into a failed call
// as call does for Run.
func modelOutput(t Tool, c Call, v any, onPanic func(string, any, []byte)) (text string, ok bool) {
	defer func() {
		if p := recover(); p != nil {
			if onPanic != nil {
				onPanic(t.Name, p, debug.Stack())
			}
			text, ok = "", false
		}
	}()
	return t.ModelOutput(c, v), true
}

// call runs a tool, turning a panic into a failed call so the turn still
// ends with finish and [DONE] and is stored.
func call(ctx context.Context, t Tool, input json.RawMessage, onPanic func(string, any, []byte)) (v any, err error, panicked bool) {
	defer func() {
		if p := recover(); p != nil {
			if onPanic != nil {
				onPanic(t.Name, p, debug.Stack())
			}
			v, err, panicked = nil, nil, true
		}
	}()
	v, err = t.Run(ctx, input)
	return v, err, false
}

// marshal is json.Marshal without HTML escaping.
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}
