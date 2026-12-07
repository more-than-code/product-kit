package uistream

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
)

// toolTurn writes the same turn as conformance/ref.mjs.
func toolTurn(w *Writer) {
	w.Chunk(Start{Type: "start"})
	w.StartStep()
	w.ReasoningStart("r1")
	w.ReasoningDelta("r1", "Think.")
	w.ReasoningEnd("r1")
	w.TextStart("t1")
	w.TextDelta("t1", "Adding ")
	w.TextDelta("t1", "now.")
	w.TextEnd("t1")
	w.Chunk(ToolInputStart{Type: "tool-input-start", ToolCallID: "call_1", ToolName: "add"})
	w.Chunk(ToolInputDelta{Type: "tool-input-delta", ToolCallID: "call_1", InputTextDelta: `{"a":1,`})
	w.Chunk(ToolInputDelta{Type: "tool-input-delta", ToolCallID: "call_1", InputTextDelta: `"b":2}`})
	w.Chunk(ToolInputAvailable{Type: "tool-input-available", ToolCallID: "call_1", ToolName: "add", Input: json.RawMessage(`{"a":1,"b":2}`)})
	w.Chunk(ToolOutputAvailable{Type: "tool-output-available", ToolCallID: "call_1", Output: map[string]int{"sum": 3}})
	w.FinishStep()
	w.StartStep()
	w.TextStart("t2")
	w.TextDelta("t2", "It is 3.")
	w.TextEnd("t2")
	w.FinishStep()
	w.Finish(FinishStop, nil)
	w.Done()
}

func TestToolTurnMatchesTypeScript(t *testing.T) {
	rec := httptest.NewRecorder()
	toolTurn(New(rec))
	got := rec.Body.String()
	if err := os.WriteFile("testdata/go-tool-turn.sse", []byte(got), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"testdata/ts77-tool-turn.sse", "testdata/ts14-tool-turn.sse"} {
		want, err := os.ReadFile(ref)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("stream differs from %s\n--- got\n%s\n--- want\n%s", ref, got, want)
		}
	}
	if h := rec.Header().Get("X-Vercel-Ai-Ui-Message-Stream"); h != "v1" {
		t.Errorf("protocol header = %q", h)
	}
}

func TestEmptyDeltaKept(t *testing.T) {
	rec := httptest.NewRecorder()
	New(rec).TextDelta("t", "")
	if want := "data: {\"type\":\"text-delta\",\"id\":\"t\",\"delta\":\"\"}\n\n"; rec.Body.String() != want {
		t.Errorf("got %q", rec.Body.String())
	}
}
