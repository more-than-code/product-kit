// Package agent runs a chat turn: model calls in a loop, the tools they ask
// for, and the turn's parts written to a UI message stream. Spike code; the
// model side is an interface so Anthropic and OpenAI share one loop.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/more-than-code/product-kit/spike/gochat/uistream"
)

// Tool is a client-side tool the model may call.
type Tool struct {
	Name        string
	Description string
	// Schema is the JSON Schema of the input, an object schema.
	Schema map[string]any
	// Run executes the call. A returned error goes back to the model as an
	// error result.
	Run func(ctx context.Context, input json.RawMessage) (any, error)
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
	ReasoningTokens  int64 `json:"reasoningTokens"`
	WebSearches      int64 `json:"webSearches"`
}

func (u *Usage) add(o Usage) {
	u.InputTokens += o.InputTokens
	u.OutputTokens += o.OutputTokens
	u.CacheReadTokens += o.CacheReadTokens
	u.CacheWriteTokens += o.CacheWriteTokens
	u.ReasoningTokens += o.ReasoningTokens
	u.WebSearches += o.WebSearches
}

// Step is what one model call returned.
type Step struct {
	Calls []Call
	// Finish is a uistream finish reason. Continue means the provider paused
	// (Anthropic's pause_turn) and the loop calls it again without results.
	Finish   string
	Continue bool
	Usage    Usage
}

// Model is one provider's conversation. It keeps the history in its own form.
type Model interface {
	// Stream runs one model call over the conversation so far, writing its
	// text, reasoning and tool-input parts to w, and appends the reply to the
	// history. step numbers the call within the turn, for part ids.
	Stream(ctx context.Context, step int, tools []Tool, w *uistream.Writer) (Step, error)
	// AddResults appends the step's tool results to the history.
	AddResults(results []Result)
}

// Options bound a turn.
type Options struct {
	MaxSteps int
	// Deadline ends the turn with an abort before the platform cuts it (780 s
	// on an 800 s function).
	Deadline time.Duration
}

// Outcome is how a turn ended, for storing it.
type Outcome struct {
	// End is "finish", "stopped", "deadline" or "error".
	End      string
	Finish   string
	Steps    int
	Usage    Usage
	Err      error
	Duration time.Duration
}

// ErrStopped is the cause of a turn's context when the user pressed Stop.
var ErrStopped = errors.New("stopped by the user")

// Run runs a turn to its end and writes it to w. ctx must not be the
// request's context: a client that goes away does not end the turn. Cancel
// ctx with cause ErrStopped for Stop. The returned Outcome is always set.
func Run(ctx context.Context, m Model, tools []Tool, w *uistream.Writer, opt Options) Outcome {
	start := time.Now()
	if opt.MaxSteps <= 0 {
		opt.MaxSteps = 8
	}
	if opt.Deadline > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, opt.Deadline, context.DeadlineExceeded)
		defer cancel()
	}
	byName := make(map[string]Tool, len(tools))
	for _, t := range tools {
		byName[t.Name] = t
	}

	out := Outcome{}
	end := func(kind string) Outcome {
		out.End = kind
		out.Duration = time.Since(start)
		return out
	}
	interrupted := func() (Outcome, bool) {
		if ctx.Err() == nil {
			return Outcome{}, false
		}
		reason := "deadline"
		if errors.Is(context.Cause(ctx), ErrStopped) {
			reason = "stopped"
		}
		w.Chunk(uistream.Abort{Type: "abort", Reason: reason})
		w.Done()
		return end(reason), true
	}

	w.Chunk(uistream.Start{Type: "start"})
	for step := 0; step < opt.MaxSteps; step++ {
		out.Steps = step + 1
		w.StartStep()
		// The last step answers without tools, so a turn never ends on a call.
		stepTools := tools
		if step == opt.MaxSteps-1 {
			stepTools = nil
		}
		res, err := m.Stream(ctx, step, stepTools, w)
		out.Usage.add(res.Usage)
		if o, ok := interrupted(); ok {
			return o
		}
		if err != nil {
			out.Err = err
			w.Error("The answer failed. Please try again.")
			w.FinishStep()
			w.Finish(uistream.FinishError, nil)
			w.Done()
			return end("error")
		}
		if res.Continue {
			w.FinishStep()
			continue
		}
		if len(res.Calls) == 0 {
			out.Finish = res.Finish
			w.FinishStep()
			w.Finish(res.Finish, nil)
			w.Done()
			return end("finish")
		}
		results := make([]Result, 0, len(res.Calls))
		for _, c := range res.Calls {
			// Stop ends the turn before the next tool runs: nothing writes after Stop.
			if o, ok := interrupted(); ok {
				return o
			}
			results = append(results, runTool(ctx, byName, c, w))
		}
		m.AddResults(results)
		w.FinishStep()
	}
	// Unreachable while the last step has no tools; kept for a provider that calls one anyway.
	out.Finish = uistream.FinishOther
	w.Finish(uistream.FinishOther, nil)
	w.Done()
	return end("finish")
}

func runTool(ctx context.Context, byName map[string]Tool, c Call, w *uistream.Writer) Result {
	fail := func(msg string) Result {
		w.Chunk(uistream.ToolOutputError{Type: "tool-output-error", ToolCallID: c.ID, ErrorText: msg})
		return Result{CallID: c.ID, Output: msg, IsError: true}
	}
	t, ok := byName[c.Name]
	if !ok {
		return fail(fmt.Sprintf("unknown tool %q", c.Name))
	}
	if !json.Valid(c.Input) {
		return fail("INVALID_JSON: the tool input was not complete JSON; call the tool again")
	}
	v, err := t.Run(ctx, c.Input)
	if err != nil {
		return fail(err.Error())
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fail("tool output could not be encoded")
	}
	w.Chunk(uistream.ToolOutputAvailable{Type: "tool-output-available", ToolCallID: c.ID, Output: json.RawMessage(b)})
	return Result{CallID: c.ID, Output: string(b)}
}

func jsonValid(b []byte) bool { return json.Valid(b) }

func quoted(b []byte) json.RawMessage {
	q, _ := json.Marshal(string(b))
	return q
}
