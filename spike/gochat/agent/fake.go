package agent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/spike/gochat/uistream"
)

// Fake is a scripted Model with no provider behind it: it writes Words words,
// one every Every, and on its first step calls the add tool when CallAdd is
// set. Used by tests and to measure Stop without spending tokens.
type Fake struct {
	Words   int
	Every   time.Duration
	CallAdd bool
	steps   int
}

func (f *Fake) AddResults([]Result) {}

func (f *Fake) Stream(ctx context.Context, step int, tools []Tool, w *uistream.Writer) (Step, error) {
	f.steps++
	if f.CallAdd && step == 0 && len(tools) > 0 {
		id := "fake-call-1"
		w.Chunk(uistream.ToolInputStart{Type: "tool-input-start", ToolCallID: id, ToolName: "add"})
		w.Chunk(uistream.ToolInputAvailable{Type: "tool-input-available", ToolCallID: id, ToolName: "add", Input: []byte(`{"a":1,"b":2}`)})
		return Step{Finish: uistream.FinishToolCalls, Calls: []Call{{ID: id, Name: "add", Input: []byte(`{"a":1,"b":2}`)}}}, nil
	}
	id := fmt.Sprintf("s%d-0", step)
	w.TextStart(id)
	t := time.NewTicker(f.Every)
	defer t.Stop()
	for i := 0; i < f.Words; i++ {
		select {
		case <-ctx.Done():
			return Step{}, ctx.Err()
		case <-t.C:
			w.TextDelta(id, strings.Repeat("x", 1+i%5)+" ")
		}
	}
	w.TextEnd(id)
	return Step{Finish: uistream.FinishStop, Usage: Usage{OutputTokens: int64(f.Words)}}, nil
}
