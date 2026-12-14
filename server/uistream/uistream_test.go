package uistream

import (
	"encoding/json"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the Go golden streams in testdata")

// toolTurn writes the same turn as the TypeScript reference streams
// testdata/ts77-tool-turn.sse (ai 7.0.77) and ts14-tool-turn.sse (ai 7.0.14).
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
	if *update {
		if err := os.WriteFile("testdata/go-tool-turn.sse", []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, ref := range []string{"testdata/go-tool-turn.sse", "testdata/ts77-tool-turn.sse", "testdata/ts14-tool-turn.sse"} {
		want, err := os.ReadFile(ref)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("stream differs from %s\n--- got\n%s\n--- want\n%s", ref, got, want)
		}
	}
	for k, v := range Headers {
		if h := rec.Header().Get(k); h != v {
			t.Errorf("header %s = %q, want %q", k, h, v)
		}
	}
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d", rec.Code)
	}
}

func TestEmptyDeltaKept(t *testing.T) {
	rec := httptest.NewRecorder()
	New(rec).TextDelta("t", "")
	if want := "data: {\"type\":\"text-delta\",\"id\":\"t\",\"delta\":\"\"}\n\n"; rec.Body.String() != want {
		t.Errorf("got %q", rec.Body.String())
	}
}

// failing is a client that has gone: every write fails.
type failing struct{ *httptest.ResponseRecorder }

var errGone = errors.New("client gone")

func (failing) Write([]byte) (int, error) { return 0, errGone }

func TestWritesStopAfterFailureButChunksAreKept(t *testing.T) {
	w := New(failing{httptest.NewRecorder()})
	w.TextStart("t")
	w.TextDelta("t", "a")
	w.TextEnd("t")
	w.Done()
	if !errors.Is(w.Err(), errGone) {
		t.Fatalf("Err = %v", w.Err())
	}
	if n := len(w.Chunks()); n != 3 {
		t.Fatalf("kept %d chunks, want 3", n)
	}
}

func TestUnencodableChunkIsDroppedAndStreamGoesOn(t *testing.T) {
	rec := httptest.NewRecorder()
	w := New(rec)
	if err := w.Chunk(map[string]any{"type": "data-x", "data": func() {}}); err == nil {
		t.Fatal("no error for a chunk that cannot be encoded")
	}
	w.Done()
	if w.Err() != nil || len(w.Chunks()) != 0 || rec.Body.String() != "data: [DONE]\n\n" {
		t.Fatalf("err %v, chunks %d, body %q", w.Err(), len(w.Chunks()), rec.Body.String())
	}
}

// Chunks are written as JSON.stringify writes them: <, > and & stay as they
// are, and a value with its own MarshalJSON keeps its bytes (here U+2028).
func TestChunkIsNotHTMLEscaped(t *testing.T) {
	rec := httptest.NewRecorder()
	w := New(rec)
	w.TextDelta("t1", "a < b & c > d")
	w.Chunk(ToolOutputAvailable{Type: "tool-output-available", ToolCallID: "c1", Output: json.RawMessage("{\"s\":\"<\u2028>\"}")})
	want := `data: {"type":"text-delta","id":"t1","delta":"a < b & c > d"}` + "\n\n" +
		"data: {\"type\":\"tool-output-available\",\"toolCallId\":\"c1\",\"output\":{\"s\":\"<\u2028>\"}}\n\n"
	if got := rec.Body.String(); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
