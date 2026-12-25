// Package uistream writes the AI SDK UI message stream (protocol v1): the
// server-sent events that the `ai` package's parseJsonEventStream,
// uiMessageChunkSchema and readUIMessageStream read, so a Go server can answer
// a web or mobile chat client built on that package.
//
// A tool turn written with this package is byte-identical to the stream the
// TypeScript SDK writes for the same turn (testdata holds both). The writer
// also keeps every chunk it wrote, so a turn whose client has gone can still
// be stored whole.
package uistream

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/more-than-code/product-kit/server/jsjson"
)

// Headers are the response headers the AI SDK sends with a UI message stream.
var Headers = map[string]string{
	"Content-Type":                  "text/event-stream",
	"Cache-Control":                 "no-cache",
	"Connection":                    "keep-alive",
	"X-Vercel-Ai-Ui-Message-Stream": "v1",
	"X-Accel-Buffering":             "no",
}

// Finish reasons the client schema accepts.
const (
	FinishStop      = "stop"
	FinishLength    = "length"
	FinishToolCalls = "tool-calls"
	FinishError     = "error"
	FinishOther     = "other"
)

// Writer sends chunks to one response. It is safe for concurrent use. After
// the first failed write it stops writing and remembers the error, so a turn
// whose client has gone keeps running to its end.
type Writer struct {
	mu     sync.Mutex
	w      http.ResponseWriter // nil in a recorder
	f      http.Flusher
	err    error
	record []any
}

// New sets the stream headers and status 200 on w and returns a Writer.
func New(w http.ResponseWriter) *Writer {
	for k, v := range Headers {
		w.Header().Set(k, v)
	}
	w.WriteHeader(http.StatusOK)
	f, _ := w.(http.Flusher)
	sw := &Writer{w: w, f: f}
	sw.flush()
	return sw
}

// NewRecorder returns a Writer that keeps the turn and sends it nowhere, for a
// turn with no browser: one a connected app asked for, say. Chunks has the turn
// and Text its reply.
func NewRecorder() *Writer { return &Writer{} }

// Err is the first write error, if any: the client has gone. Writing
// stops after it, and Chunks still keeps what follows.
func (s *Writer) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

func (s *Writer) flush() {
	if s.f != nil {
		s.f.Flush()
	}
}

// write sends one line; s.mu must be held.
func (s *Writer) write(line string) {
	if s.w == nil || s.err != nil {
		return
	}
	if _, err := s.w.Write([]byte(line)); err != nil {
		s.err = err
		return
	}
	s.flush()
}

// Chunk writes one chunk. Chunk values are the structs below, or any value
// whose JSON has a "type" the client schema accepts (for example a data- part).
// A chunk that cannot be encoded as JSON is neither written nor kept, and its
// error is returned; the stream goes on.
//
// The JSON is written as JSON.stringify writes it as far as encoding/json
// can: <, > and & are not escaped. Go still escapes U+2028 and U+2029 in a
// string; a value whose MarshalJSON writes them (a jsjson.Object, or a
// json.RawMessage made by jsjson) keeps them as written.
func (s *Writer) Chunk(c any) error {
	b, err := marshal(c)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.record = append(s.record, c)
	s.write("data: " + string(b) + "\n\n")
	return nil
}

// Chunks returns every chunk written, including those after the client left,
// so the turn can be stored as if the client had stayed.
func (s *Writer) Chunks() []any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]any(nil), s.record...)
}

// Text is what the turn has said so far, without reasoning, tool calls or error
// texts: each text part trimmed, with a blank line between two, so that Markdown
// keeps them apart. It reads the parts written with TextStart and TextDelta, or
// as Part and Delta values.
func (s *Writer) Text() string {
	var parts []*strings.Builder
	open := map[string]int{} // part id to its index; a later step may use an id again
	begin := func(id string) int {
		open[id] = len(parts)
		parts = append(parts, &strings.Builder{})
		return open[id]
	}
	for _, c := range s.Chunks() {
		switch c := c.(type) {
		case Part:
			if c.Type == "text-start" {
				begin(c.ID)
			}
		case Delta:
			if c.Type != "text-delta" {
				continue
			}
			i, ok := open[c.ID]
			if !ok {
				i = begin(c.ID)
			}
			parts[i].WriteString(c.Delta)
		}
	}
	var said []string
	for _, p := range parts {
		if text := jsjson.Trim(p.String()); text != "" {
			said = append(said, text)
		}
	}
	return strings.Join(said, "\n\n")
}

// Done writes the closing [DONE] line.
func (s *Writer) Done() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.write("data: [DONE]\n\n")
}

// Chunk types, with fields in the order the TypeScript SDK writes them.

// Start opens the assistant message.
type Start struct {
	Type            string `json:"type"`
	MessageID       string `json:"messageId,omitempty"`
	MessageMetadata any    `json:"messageMetadata,omitempty"`
}

// Step is start-step or finish-step: one model call.
type Step struct {
	Type string `json:"type"`
}

// Part opens or closes a text or reasoning part (text-start, text-end,
// reasoning-start, reasoning-end).
type Part struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// Delta adds to an open text or reasoning part.
type Delta struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Delta string `json:"delta"`
}

// ToolInputStart opens a tool call; ProviderExecuted marks a tool the
// provider runs itself (web search).
type ToolInputStart struct {
	Type             string `json:"type"`
	ToolCallID       string `json:"toolCallId"`
	ToolName         string `json:"toolName"`
	ProviderExecuted bool   `json:"providerExecuted,omitempty"`
}

// ToolInputDelta adds to a tool call's input as it streams.
type ToolInputDelta struct {
	Type           string `json:"type"`
	ToolCallID     string `json:"toolCallId"`
	InputTextDelta string `json:"inputTextDelta"`
}

// ToolInputAvailable carries a tool call's whole input.
type ToolInputAvailable struct {
	Type             string          `json:"type"`
	ToolCallID       string          `json:"toolCallId"`
	ToolName         string          `json:"toolName"`
	Input            json.RawMessage `json:"input"`
	ProviderExecuted bool            `json:"providerExecuted,omitempty"`
}

// ToolOutputAvailable carries a tool call's result.
type ToolOutputAvailable struct {
	Type             string `json:"type"`
	ToolCallID       string `json:"toolCallId"`
	Output           any    `json:"output"`
	ProviderExecuted bool   `json:"providerExecuted,omitempty"`
}

// ToolOutputError reports a failed tool call.
type ToolOutputError struct {
	Type             string `json:"type"`
	ToolCallID       string `json:"toolCallId"`
	ErrorText        string `json:"errorText"`
	ProviderExecuted bool   `json:"providerExecuted,omitempty"`
}

// SourceURL is a source the answer cites, such as a web search result.
type SourceURL struct {
	Type     string `json:"type"`
	SourceID string `json:"sourceId"`
	URL      string `json:"url"`
	Title    string `json:"title,omitempty"`
}

// Error reports a failed turn to the client.
type Error struct {
	Type      string `json:"type"`
	ErrorText string `json:"errorText"`
}

// Abort ends a turn that was stopped or ran out of time.
type Abort struct {
	Type   string `json:"type"`
	Reason string `json:"reason,omitempty"`
}

// Finish ends a turn that ran to its end.
type Finish struct {
	Type            string `json:"type"`
	FinishReason    string `json:"finishReason,omitempty"`
	MessageMetadata any    `json:"messageMetadata,omitempty"`
}

// Helpers for the common chunks.

func (s *Writer) Start(messageID string) { s.Chunk(Start{Type: "start", MessageID: messageID}) }
func (s *Writer) StartStep()             { s.Chunk(Step{Type: "start-step"}) }
func (s *Writer) FinishStep()            { s.Chunk(Step{Type: "finish-step"}) }
func (s *Writer) TextStart(id string)    { s.Chunk(Part{Type: "text-start", ID: id}) }
func (s *Writer) TextDelta(id, d string) { s.Chunk(Delta{Type: "text-delta", ID: id, Delta: d}) }
func (s *Writer) TextEnd(id string)      { s.Chunk(Part{Type: "text-end", ID: id}) }
func (s *Writer) ReasoningStart(id string) {
	s.Chunk(Part{Type: "reasoning-start", ID: id})
}
func (s *Writer) ReasoningDelta(id, d string) {
	s.Chunk(Delta{Type: "reasoning-delta", ID: id, Delta: d})
}
func (s *Writer) ReasoningEnd(id string) { s.Chunk(Part{Type: "reasoning-end", ID: id}) }
func (s *Writer) Error(text string)      { s.Chunk(Error{Type: "error", ErrorText: text}) }
func (s *Writer) Finish(reason string, metadata any) {
	s.Chunk(Finish{Type: "finish", FinishReason: reason, MessageMetadata: metadata})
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
