// Package uistream writes the AI SDK UI message stream (protocol v1): the
// server-sent events that the `ai` package's parseJsonEventStream,
// uiMessageChunkSchema and readUIMessageStream read. Spike code.
package uistream

import (
	"encoding/json"
	"net/http"
	"sync"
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
	w      http.ResponseWriter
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

// Err is the first write error, if any.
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

func (s *Writer) raw(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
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
func (s *Writer) Chunk(c any) {
	s.mu.Lock()
	s.record = append(s.record, c)
	s.mu.Unlock()
	b, err := json.Marshal(c)
	if err != nil {
		s.mu.Lock()
		if s.err == nil {
			s.err = err
		}
		s.mu.Unlock()
		return
	}
	s.raw("data: " + string(b) + "\n\n")
}

// Chunks returns every chunk written, including those after the client left,
// so the turn can be stored as if the client had stayed.
func (s *Writer) Chunks() []any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]any(nil), s.record...)
}

// Done writes the closing [DONE] line.
func (s *Writer) Done() { s.raw("data: [DONE]\n\n") }

// Chunk types, with fields in the order the TypeScript SDK writes them.

type Start struct {
	Type            string `json:"type"`
	MessageID       string `json:"messageId,omitempty"`
	MessageMetadata any    `json:"messageMetadata,omitempty"`
}

type Step struct {
	Type string `json:"type"`
}

type Part struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type Delta struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Delta string `json:"delta"`
}

type ToolInputStart struct {
	Type             string `json:"type"`
	ToolCallID       string `json:"toolCallId"`
	ToolName         string `json:"toolName"`
	ProviderExecuted bool   `json:"providerExecuted,omitempty"`
}

type ToolInputDelta struct {
	Type           string `json:"type"`
	ToolCallID     string `json:"toolCallId"`
	InputTextDelta string `json:"inputTextDelta"`
}

type ToolInputAvailable struct {
	Type             string          `json:"type"`
	ToolCallID       string          `json:"toolCallId"`
	ToolName         string          `json:"toolName"`
	Input            json.RawMessage `json:"input"`
	ProviderExecuted bool            `json:"providerExecuted,omitempty"`
}

type ToolOutputAvailable struct {
	Type             string `json:"type"`
	ToolCallID       string `json:"toolCallId"`
	Output           any    `json:"output"`
	ProviderExecuted bool   `json:"providerExecuted,omitempty"`
}

type ToolOutputError struct {
	Type             string `json:"type"`
	ToolCallID       string `json:"toolCallId"`
	ErrorText        string `json:"errorText"`
	ProviderExecuted bool   `json:"providerExecuted,omitempty"`
}

type SourceURL struct {
	Type     string `json:"type"`
	SourceID string `json:"sourceId"`
	URL      string `json:"url"`
	Title    string `json:"title,omitempty"`
}

type Error struct {
	Type      string `json:"type"`
	ErrorText string `json:"errorText"`
}

type Abort struct {
	Type   string `json:"type"`
	Reason string `json:"reason,omitempty"`
}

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
