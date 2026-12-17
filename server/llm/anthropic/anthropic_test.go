package anthropic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/uistream"
)

var update = flag.Bool("update", false, "rewrite the golden UI streams in testdata")

// provider replays recorded Messages streams (testdata/anthropic), one per
// call, and keeps each request body.
type provider struct {
	mu      sync.Mutex
	files   []string
	bodies  []map[string]any
	headers []http.Header
}

func (p *provider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	p.mu.Lock()
	n := len(p.bodies)
	p.bodies = append(p.bodies, body)
	p.headers = append(p.headers, r.Header.Clone())
	p.mu.Unlock()
	if n >= len(p.files) {
		http.Error(w, `{"type":"error","error":{"type":"invalid_request_error","message":"no more recordings"}}`, http.StatusBadRequest)
		return
	}
	b, err := os.ReadFile("testdata/anthropic/" + p.files[n] + ".sse")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = w.Write(b)
}

func newModel(t *testing.T, h http.Handler) *Model {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Model{
		Client:    sdk.NewClient(option.WithAPIKey("test"), option.WithBaseURL(srv.URL), option.WithMaxRetries(0)),
		ModelID:   "claude-haiku-5-5",
		System:    "Answer briefly.",
		Effort:    sdk.OutputConfigEffortLow,
		MaxTokens: 16000,
		Messages:  []sdk.MessageParam{sdk.NewUserMessage(sdk.NewTextBlock("add 1 and 2"))},
	}
}

var add = agent.Tool{
	Name:        "add",
	Description: "Adds two numbers.",
	Schema: map[string]any{
		"type":                 "object",
		"properties":           map[string]any{"a": map[string]any{"type": "number"}, "b": map[string]any{"type": "number"}},
		"required":             []any{"a", "b"},
		"additionalProperties": false,
	},
	Run: func(_ context.Context, in json.RawMessage) (any, error) {
		var v struct{ A, B float64 }
		if err := json.Unmarshal(in, &v); err != nil {
			return nil, err
		}
		return map[string]float64{"sum": v.A + v.B}, nil
	},
}

func turn(t *testing.T, m *Model, tools []agent.Tool, opt agent.Options) (agent.Outcome, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	out := agent.Run(context.Background(), m, tools, uistream.New(rec), opt)
	return out, rec.Body.String()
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

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestToolTurn(t *testing.T) {
	p := &provider{files: []string{"tool-call", "answer"}}
	m := newModel(t, p)
	out, got := turn(t, m, []agent.Tool{add}, agent.Options{})
	if out.End != agent.EndFinish || out.Finish != uistream.FinishStop || out.Steps != 2 || out.UsagePartial {
		t.Fatalf("outcome = %+v", out)
	}
	want := agent.Usage{InputTokens: 918, OutputTokens: 107}
	if out.Usage != want {
		t.Errorf("usage = %+v, want %+v", out.Usage, want)
	}
	golden(t, "tool-turn.sse", got)

	first := jsonOf(p.bodies[0])
	for _, want := range []string{
		`"thinking":{"display":"summarized","type":"adaptive"}`,
		`"output_config":{"effort":"low"}`,
		`"cache_control":{"type":"ephemeral"}`,
		`"eager_input_streaming":true`,
		`"input_schema":{"additionalProperties":false,"properties":{"a":{"type":"number"},"b":{"type":"number"}},"required":["a","b"],"type":"object"}`,
		`"model":"claude-haiku-5-5"`,
		`"stream":true`,
	} {
		if !strings.Contains(first, want) {
			t.Errorf("first request lacks %s:\n%s", want, first)
		}
	}
	if strings.Contains(first, "tool_choice") || strings.Contains(first, "web_search") {
		t.Errorf("first request has tool_choice or web search:\n%s", first)
	}
	// The second call carries the call and its result.
	second := jsonOf(p.bodies[1]["messages"])
	for _, want := range []string{`"id":"toolu_015qSNgRy7xgHM2kzkit92XL"`, `"tool_use_id":"toolu_015qSNgRy7xgHM2kzkit92XL"`, `"text":"{\"sum\":42}"`} {
		if !strings.Contains(second, want) {
			t.Errorf("second request lacks %s:\n%s", want, second)
		}
	}
	if len(m.Messages) != 4 {
		t.Errorf("conversation has %d messages, want 4", len(m.Messages))
	}
}

// A step that thought before its call (hand-written stream: the recorded
// tool step did not think) sends the thinking block back unchanged.
func TestThinkingGoesBack(t *testing.T) {
	p := &provider{files: []string{"tool-call-thinking", "answer"}}
	m := newModel(t, p)
	out, _ := turn(t, m, []agent.Tool{add}, agent.Options{})
	if out.End != agent.EndFinish || out.Steps != 2 {
		t.Fatalf("outcome = %+v", out)
	}
	second := jsonOf(p.bodies[1]["messages"])
	for _, want := range []string{`"signature":"sig"`, `"type":"thinking"`, `"thinking":"Need the sum."`, `"tool_use_id":"toolu_1"`} {
		if !strings.Contains(second, want) {
			t.Errorf("second request lacks %s:\n%s", want, second)
		}
	}
}

// Recorded: two searches in one step, their results, summarized thinking
// and cited text.
func TestWebSearchTurn(t *testing.T) {
	p := &provider{files: []string{"web-search"}}
	m := newModel(t, p)
	m.WebSearchMaxUses = 2
	out, got := turn(t, m, nil, agent.Options{})
	if out.End != agent.EndFinish || out.Finish != uistream.FinishStop || out.Steps != 1 {
		t.Fatalf("outcome = %+v", out)
	}
	want := agent.Usage{InputTokens: 6, OutputTokens: 421, CacheReadTokens: 12268, CacheWriteTokens: 16047, ReasoningTokens: 217, WebSearches: 2}
	if out.Usage != want {
		t.Errorf("usage = %+v, want %+v", out.Usage, want)
	}
	golden(t, "web-search-turn.sse", got)
	if n := strings.Count(got, `"type":"tool-output-available"`); n != 2 {
		t.Errorf("%d tool outputs, want 2 (one per search)", n)
	}
	if n := strings.Count(got, `"type":"source-url"`); n != 18 {
		t.Errorf("%d source-url parts, want 18", n)
	}
	if !strings.Contains(got, `"delta":"Go 1.27, released on"`) || strings.Contains(got, "encrypted_content") {
		t.Errorf("stream:\n%s", got)
	}
}

// The final step keeps its tools and sends tool_choice none.
func TestFinalStepForbidsToolCalls(t *testing.T) {
	p := &provider{files: []string{"tool-call", "answer"}}
	m := newModel(t, p)
	m.WebSearchMaxUses = 2
	out, _ := turn(t, m, []agent.Tool{add}, agent.Options{MaxSteps: 2})
	if out.End != agent.EndFinish || out.Steps != 2 {
		t.Fatalf("outcome = %+v", out)
	}
	second := jsonOf(p.bodies[1])
	for _, want := range []string{`"tool_choice":{"type":"none"}`, `"name":"add"`, `"type":"web_search_20260318"`, `"max_uses":2`} {
		if !strings.Contains(second, want) {
			t.Errorf("final request lacks %s:\n%s", want, second)
		}
	}
	if strings.Contains(jsonOf(p.bodies[0]), "tool_choice") {
		t.Error("tool_choice on a step that may call tools")
	}
}

// Web search 20260318 may run its searches from a code execution step
// (hand-written stream): both result blocks complete their tool parts, and
// the search's results become source-url parts.
func TestWebSearchCodeExecutionTurn(t *testing.T) {
	p := &provider{files: []string{"web-search-code-execution"}}
	m := newModel(t, p)
	m.WebSearchMaxUses = 2
	out, got := turn(t, m, nil, agent.Options{})
	if out.End != agent.EndFinish || out.Usage.WebSearches != 1 {
		t.Fatalf("outcome = %+v", out)
	}
	golden(t, "web-search-code-execution-turn.sse", got)
	if n := strings.Count(got, `"type":"tool-output-available"`); n != 2 {
		t.Errorf("%d tool outputs, want 2 (search and code execution)", n)
	}
	if n := strings.Count(got, `"type":"source-url"`); n != 2 {
		t.Errorf("%d source-url parts, want 2", n)
	}
	if strings.Contains(got, "encrypted_content") {
		t.Error("the default output shows encrypted content")
	}
}

// The app shapes a provider tool's output (Briefed reads {sources: [...]}).
func TestServerToolOutputHook(t *testing.T) {
	p := &provider{files: []string{"web-search-code-execution"}}
	m := newModel(t, p)
	m.WebSearchMaxUses = 2
	var seen []string
	m.ServerToolOutput = func(r ServerToolResult) any {
		seen = append(seen, r.Type+":"+r.ToolUseID)
		if results, ok := WebSearchResults(r.Content); ok && r.Type == "web_search_tool_result" {
			return map[string]any{"sources": results}
		}
		return DefaultServerToolOutput(r)
	}
	_, got := turn(t, m, nil, agent.Options{})
	if strings.Join(seen, ",") != "web_search_tool_result:srvtoolu_1,code_execution_tool_result:srvtoolu_2" {
		t.Fatalf("hook saw %v", seen)
	}
	want := `{"type":"tool-output-available","toolCallId":"srvtoolu_1","output":{"sources":[{"url":"https://go.dev/doc/devel/release","title":"Release History"},{"url":"https://go.dev/blog/","title":"The Go Blog"}]},"providerExecuted":true}`
	if !strings.Contains(got, want) {
		t.Errorf("missing %s in\n%s", want, got)
	}
}

// A step cut off by max_tokens runs no tool, even with a call in it.
func TestMaxTokensRunsNoTool(t *testing.T) {
	ran := false
	tool := add
	tool.Run = func(context.Context, json.RawMessage) (any, error) { ran = true; return nil, nil }
	m := newModel(t, &provider{files: []string{"max-tokens"}})
	out, got := turn(t, m, []agent.Tool{tool}, agent.Options{})
	if ran || out.End != agent.EndFinish || out.Finish != uistream.FinishLength {
		t.Fatalf("ran %v, outcome %+v", ran, out)
	}
	// The cut-off input is shown as a string, so the chunk stays valid JSON.
	if !strings.Contains(got, `"input":"{\"a\": 123456789.123456789"`) {
		t.Errorf("cut-off input not shown as a string:\n%s", got)
	}
	// Its part is closed, so no client shows it running.
	if !strings.Contains(got, `{"type":"tool-output-error","toolCallId":"toolu_01AuYu6LoNYSZMjNhELcLfBm","errorText":"not run: the answer was cut off"}`) {
		t.Errorf("dropped call left open:\n%s", got)
	}
}

func TestContextWindowFinishesLength(t *testing.T) {
	m := newModel(t, &provider{files: []string{"context-window"}})
	out, got := turn(t, m, []agent.Tool{add}, agent.Options{})
	if out.Finish != uistream.FinishLength || !strings.Contains(got, `"toolCallId":"toolu_9","errorText":"not run: the answer was cut off"`) {
		t.Fatalf("outcome %+v\n%s", out, got)
	}
}

// A paused step with a container: the next call sends the container back.
// A failed web search shows as a failed tool part. Thinking tokens are
// counted.
func TestPausedStepKeepsContainer(t *testing.T) {
	p := &provider{files: []string{"paused", "answer"}}
	m := newModel(t, p)
	m.WebSearchMaxUses = 1
	m.System = ""
	out, got := turn(t, m, nil, agent.Options{})
	if out.End != agent.EndFinish || out.Steps != 2 || out.Usage.ReasoningTokens != 7 {
		t.Fatalf("outcome = %+v", out)
	}
	if _, ok := p.bodies[0]["container"]; ok {
		t.Error("first call sent a container")
	}
	if c := p.bodies[1]["container"]; c != "container_abc" {
		t.Errorf("second call container = %v", c)
	}
	if _, ok := p.bodies[0]["system"]; ok {
		t.Error("an empty system prompt was sent")
	}
	if !strings.Contains(got, `{"type":"tool-output-error","toolCallId":"srvtoolu_9","errorText":"max_uses_exceeded","providerExecuted":true}`) || strings.Contains(got, `"source-url"`) {
		t.Errorf("failed search:\n%s", got)
	}
}

func TestRefusalFinishesOther(t *testing.T) {
	m := newModel(t, &provider{files: []string{"refusal"}})
	out, got := turn(t, m, []agent.Tool{add}, agent.Options{})
	if out.End != agent.EndFinish || out.Finish != uistream.FinishOther {
		t.Fatalf("outcome = %+v", out)
	}
	if !strings.HasSuffix(got, "data: {\"type\":\"finish\",\"finishReason\":\"other\"}\n\ndata: [DONE]\n\n") {
		t.Errorf("stream end:\n%s", got)
	}
}

func TestProviderErrorEndsTurn(t *testing.T) {
	m := newModel(t, &provider{}) // answers 400
	out, got := turn(t, m, nil, agent.Options{})
	var apiErr *sdk.Error
	if out.End != agent.EndError || !errors.As(out.Err, &apiErr) || apiErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("outcome = %+v", out)
	}
	if strings.Contains(got, "no more recordings") {
		t.Error("the provider's message reached the stream")
	}
}

// Stop mid-stream: the call returns the input count it had, and the
// outcome says the usage is partial.
func TestStopMidStream(t *testing.T) {
	release := make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		b, _ := os.ReadFile("testdata/anthropic/answer.sse")
		head := string(b)[:strings.Index(string(b), "event: content_block_stop")]
		_, _ = io.WriteString(w, head)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	defer close(release)
	m := newModel(t, h)
	ctx, cancel := context.WithCancelCause(context.Background())
	rec := httptest.NewRecorder()
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel(errors.New("stopped by the user"))
	}()
	out := agent.Run(ctx, m, nil, uistream.New(rec), agent.Options{})
	if out.End != agent.EndStopped || !out.UsagePartial || out.Usage.InputTokens != 498 {
		t.Fatalf("outcome = %+v", out)
	}
	if c := out.Calls[0]; !c.CutOff || c.Model != "claude-haiku-5-5" || c.Bytes == 0 || c.Usage.InputTokens != 498 {
		t.Errorf("cut-off call = %+v", c)
	}
	got := rec.Body.String()
	if !strings.Contains(got, `"delta":"The sum is 42."`) || !strings.HasSuffix(got, "data: {\"type\":\"abort\",\"reason\":\"stopped\"}\n\ndata: [DONE]\n\n") {
		t.Fatalf("stream:\n%s", got)
	}
}

func TestInputSchemaKeepsKeywords(t *testing.T) {
	s := inputSchema(map[string]any{
		"type":       "object",
		"properties": map[string]any{"q": map[string]any{"type": "string"}},
		"required":   []string{"q"},
		"$defs":      map[string]any{"x": map[string]any{}},
	})
	got := jsonOf(s)
	want := `{"properties":{"q":{"type":"string"}},"required":["q"],"type":"object","$defs":{"x":{}}}`
	if got != want {
		t.Fatalf("schema = %s, want %s", got, want)
	}
}

// The answering model and the 1-hour cache writes reach Outcome.Calls: a
// refusal fallback answered from another model, and message_start split
// the cache writes.
func TestCallsReportModelAndCacheSplit(t *testing.T) {
	for _, tc := range []struct {
		name        string
		final, w1h  int64
		wantW, want int64
	}{
		{"split kept", 300, 100, 300, 100},
		{"capped at the final count", 50, 100, 50, 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				b, _ := os.ReadFile("testdata/anthropic/answer.sse")
				s := strings.Replace(string(b), `"model":"claude-haiku-5-5"`, `"model":"claude-sonnet-5"`, 1)
				s = strings.Replace(s, `"cache_creation_input_tokens":0,"cache_read_input_tokens":0,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":0}`,
					fmt.Sprintf(`"cache_creation_input_tokens":300,"cache_read_input_tokens":0,"cache_creation":{"ephemeral_5m_input_tokens":%d,"ephemeral_1h_input_tokens":%d}`, 300-tc.w1h, tc.w1h), 1)
				s = strings.Replace(s, `"input_tokens":498,"cache_creation_input_tokens":0,"cache_read_input_tokens":0,"output_tokens":41`,
					fmt.Sprintf(`"input_tokens":498,"cache_creation_input_tokens":%d,"cache_read_input_tokens":0,"output_tokens":41`, tc.final), 1)
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, s)
			})
			out, _ := turn(t, newModel(t, h), nil, agent.Options{})
			if out.End != agent.EndFinish || len(out.Calls) != 1 {
				t.Fatalf("outcome = %+v", out)
			}
			c := out.Calls[0]
			if c.Model != "claude-sonnet-5" || c.CutOff || c.Usage.CacheWriteTokens != tc.wantW || c.Usage.CacheWrite1hTokens != tc.want || c.Usage.OutputTokens != 41 || c.Bytes == 0 {
				t.Errorf("call = %+v", c)
			}
		})
	}
}

// A tool's SchemaJSON goes to the model as written, keys in order, in place
// of Schema.
func TestSchemaJSONKeepsKeyOrder(t *testing.T) {
	var body []byte
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		http.Error(w, `{"type":"error","error":{"type":"invalid_request_error","message":"stop"}}`, http.StatusBadRequest)
	})
	tool := add
	tool.SchemaJSON = json.RawMessage(`{"type":"object","properties":{"z":{"type":"string","description":"last first"},"a":{"type":"number"}},"required":["z","a"],"additionalProperties":false}`)
	turn(t, newModel(t, h), []agent.Tool{tool}, agent.Options{})
	want := `"input_schema":{"type":"object","properties":{"z":{"type":"string","description":"last first"},"a":{"type":"number"}},"required":["z","a"],"additionalProperties":false}`
	if !bytes.Contains(body, []byte(want)) {
		t.Fatalf("request lacks %s:\n%s", want, body)
	}
}

// A PrepareStep note is appended to Messages and kept, so each request
// starts with the one before it: as a system message where the model takes
// one, else as a text block ending the last user message.
func TestNoteIsKeptInTheConversation(t *testing.T) {
	for _, tc := range []struct {
		model     string
		fallbacks bool
		system    bool
	}{
		{"claude-haiku-5-5", false, true},
		{"claude-opus-5-5", true, true},
		{"claude-sonnet-5-5", false, true},
		{"claude-sonnet-5-5", true, false},
		{"claude-sonnet-5", false, false},
		{"claude-haiku-4-5", false, false},
	} {
		t.Run(fmt.Sprintf("%s fallbacks=%v", tc.model, tc.fallbacks), func(t *testing.T) {
			p := &provider{files: []string{"tool-call", "answer"}}
			m := newModel(t, p)
			m.ModelID = tc.model
			m.Fallbacks = tc.fallbacks
			out, got := turn(t, m, []agent.Tool{add}, agent.Options{PrepareStep: func(s agent.StepInfo) agent.StepPlan {
				if s.Step == 0 {
					return agent.StepPlan{Note: "Use add once."}
				}
				return agent.StepPlan{}
			}})
			if out.End != agent.EndFinish || out.Steps != 2 {
				t.Fatalf("outcome = %+v", out)
			}
			first, _ := p.bodies[0]["messages"].([]any)
			second, _ := p.bodies[1]["messages"].([]any)
			if len(second) <= len(first) || jsonOf(second[:len(first)]) != jsonOf(first) {
				t.Fatalf("second request does not start with the first:\n%s\n%s", jsonOf(first), jsonOf(second))
			}
			note := jsonOf(first[len(first)-1])
			if tc.system {
				if note != `{"content":[{"text":"Use add once.","type":"text"}],"role":"system"}` || len(first) != 2 {
					t.Errorf("first request ends with %s", note)
				}
			} else {
				if len(first) != 1 || !strings.Contains(note, `"role":"user"`) || !strings.HasSuffix(note, `{"text":"Use add once.","type":"text"}],"role":"user"}`) || strings.Contains(jsonOf(first), `"role":"system"`) {
					t.Errorf("first request ends with %s", note)
				}
			}
			if strings.Contains(jsonOf(p.bodies[1]["messages"].([]any)[len(first):]), "Use add once.") {
				t.Error("the note was sent twice")
			}
			if strings.Contains(got, "Use add once.") {
				t.Error("the note reached the stream")
			}
			for _, h := range p.headers {
				for _, v := range h.Values("anthropic-beta") {
					if strings.Contains(v, "mid-conversation") {
						t.Errorf("beta header %s", v)
					}
				}
			}
		})
	}
}

// After a paused step the conversation ends with the assistant's server
// tool use: a note for a model without system notes is a user message.
func TestNoteAfterPauseForModelWithoutSystemNotes(t *testing.T) {
	m := &Model{ModelID: "claude-sonnet-5", Messages: []sdk.MessageParam{
		sdk.NewUserMessage(sdk.NewTextBlock("hi")),
		sdk.NewAssistantMessage(sdk.NewTextBlock("searching")),
	}}
	m.addNote("n")
	if len(m.Messages) != 3 || jsonOf(m.Messages[2]) != `{"content":[{"text":"n","type":"text"}],"role":"user"}` || jsonOf(m.Messages[0]) != `{"content":[{"text":"hi","type":"text"}],"role":"user"}` {
		t.Fatalf("messages = %s", jsonOf(m.Messages))
	}
}
