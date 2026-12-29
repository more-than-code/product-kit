package guardrail

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/uistream"
)

// turnRun is one turn whose stream is open.
type turnRun struct {
	g     *Guard
	t     Turn
	payer payer
	tools []agent.Tool
	w     *uistream.Writer
}

func (r turnRun) do(ctx context.Context, p Prepared) agent.Outcome {
	start := r.g.now()
	opt := r.t.Options
	if opt.Deadline <= 0 {
		opt.Deadline = agent.DefaultDeadline
	}
	ctx, cancel := context.WithTimeout(ctx, opt.Deadline) // The checks count in the turn's time too.
	defer cancel()

	for _, re := range r.g.rules.Blocked {
		if r.t.FollowUp == nil && re.MatchString(p.Text) {
			return r.refuse(start, r.g.rules.Refusal)
		}
	}
	if r.g.rules.CheckTopics {
		ok, line, err := r.g.onTopic(ctx, p, r.t.FollowUp != nil, r.payer)
		if err != nil {
			return r.fail(ctx, start, err)
		}
		if !ok {
			return r.refuse(start, line)
		}
	}
	model, err := r.t.Model(ctx, p)
	if err == nil && model == nil {
		err = errors.New("guardrail: Turn.Model returned no model")
	}
	if err != nil {
		return r.fail(ctx, start, err)
	}
	if most := r.g.rules.MaxToolCalls + 1; opt.MaxSteps <= 0 || opt.MaxSteps > most {
		opt.MaxSteps = most // The last step has no tools.
	}
	opt.PrepareStep = r.g.prepareStep(opt.PrepareStep)
	return agent.Run(ctx, &metered{Model: model, run: r, input: p.size()}, r.tools, r.w, opt)
}

// refuse ends the turn with one of the product's refusal lines, as a reply.
func (r turnRun) refuse(start time.Time, line string) agent.Outcome {
	const id = "refusal"
	r.w.Start(r.t.Options.MessageID)
	r.w.StartStep()
	r.w.TextStart(id)
	r.w.TextDelta(id, line)
	r.w.TextEnd(id)
	r.w.FinishStep()
	r.w.Finish(uistream.FinishStop, map[string]string{"end": EndRefused})
	r.w.Done()
	return agent.Outcome{End: EndRefused, Finish: uistream.FinishStop, Duration: r.g.now().Sub(start)}
}

// fail ends a turn that broke, stopped or ran out of time before its reply,
// with the parts agent.Run would write.
func (r turnRun) fail(ctx context.Context, start time.Time, err error) agent.Outcome {
	out := agent.Outcome{Duration: r.g.now().Sub(start)}
	r.w.Start(r.t.Options.MessageID)
	var limit *Refused
	switch {
	case ctx.Err() != nil:
		out.End = agent.EndStopped
		if errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
			out.End = agent.EndDeadline
		}
		r.w.Chunk(uistream.Abort{Type: "abort", Reason: out.End})
	case errors.As(err, &limit): // The cap was reached since the check before the stream.
		out.End, out.Finish = agent.EndFinish, uistream.FinishLength
		r.w.Finish(uistream.FinishLength, nil)
	default:
		out.End, out.Err = agent.EndError, err
		text := r.t.Options.ErrorText
		if text == "" {
			text = agent.DefaultErrorText
		}
		r.w.Error(text)
		r.w.Finish(uistream.FinishError, nil)
	}
	r.w.Done()
	return out
}

// metered is the product's model under the spend caps: each call starts only
// when it fits, and is recorded when it ends.
type metered struct {
	agent.Model
	run   turnRun
	names map[string]string // the tool of each call of the last step, by the call's id
	input int               // the bytes the next call sends, without the tools' own descriptions
	model string            // the model that answered last
}

func (p Prepared) size() int {
	n := len(p.System) + len(p.Text)
	for _, m := range p.History {
		n += len(m.Text)
	}
	return n
}

func (m *metered) Stream(ctx context.Context, req agent.Request, w *uistream.Writer) (agent.Step, error) {
	g := m.run.g
	release, err := g.spend.hold(ctx, m.run.payer)
	var limit *Refused
	if errors.As(err, &limit) {
		return agent.Step{Finish: uistream.FinishLength}, nil // What is written stays; the reply ends here.
	}
	if err != nil {
		return agent.Step{}, err
	}
	defer release()
	before := len(w.Chunks())
	step, err := m.Model.Stream(ctx, req, w)
	m.model = cmp.Or(step.Model, m.model)
	call := agent.ModelCall{Model: m.model, Usage: step.Usage, CutOff: err != nil, Bytes: streamed(w.Chunks()[before:])}
	g.spend.record(ctx, m.run.payer, estimated(ctx, call, m.input))
	m.input += int(call.Bytes)
	if step.Usage.OutputTokens > g.rules.MaxReplyTokens {
		g.log.Error("guardrail: a reply is longer than MaxReplyTokens; does the model get Prepared.MaxTokens?", "chat", g.rules.Name)
	}
	m.names = make(map[string]string, len(step.Calls))
	for _, c := range step.Calls {
		m.names[c.ID] = c.Name
	}
	return step, err
}

// AddResults marks a failed call's text as data: it can quote what a program
// or another person wrote, as a result can.
func (m *metered) AddResults(results []agent.Result) {
	results = slices.Clone(results)
	for i, r := range results {
		if r.IsError && r.Output != ErrToolCalls.Error() {
			results[i].Output = m.run.g.ToolText(m.names[r.CallID], r.Output)
		}
		m.input += len(results[i].Output)
	}
	m.Model.AddResults(results)
}

// streamed counts the bytes of text, reasoning and tool input, as agent.Run
// does for ModelCall.Bytes.
func streamed(chunks []any) (n int64) {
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
