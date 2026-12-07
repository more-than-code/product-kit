package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

// fakeOpenAI replays a Chat Completions tool turn: text and an add call, then an answer.
func fakeOpenAI(t *testing.T) (*httptest.Server, *[]map[string]any) {
	var calls atomic.Int32
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "text/event-stream")
		n := calls.Add(1)
		chunk := func(delta, finish string) string {
			f := "null"
			if finish != "" {
				f = `"` + finish + `"`
			}
			return fmt.Sprintf(`data: {"id":"c%d","object":"chat.completion.chunk","created":1,"model":"gpt-5.6-luna","choices":[{"index":0,"delta":%s,"finish_reason":%s}]}`+"\n\n", n, delta, f)
		}
		usage := fmt.Sprintf(`data: {"id":"c%d","object":"chat.completion.chunk","created":1,"model":"gpt-5.6-luna","choices":[],"usage":{"prompt_tokens":90,"completion_tokens":12,"total_tokens":102,"prompt_tokens_details":{"cached_tokens":64}}}`+"\n\n", n)
		var b strings.Builder
		if n == 1 {
			b.WriteString(chunk(`{"role":"assistant","content":"Adding."}`, ""))
			b.WriteString(chunk(`{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"add","arguments":""}}]}`, ""))
			b.WriteString(chunk(`{"tool_calls":[{"index":0,"function":{"arguments":"{\"a\":1,"}}]}`, ""))
			b.WriteString(chunk(`{"tool_calls":[{"index":0,"function":{"arguments":"\"b\":2}"}}]}`, ""))
			b.WriteString(chunk(`{}`, "tool_calls"))
		} else {
			b.WriteString(chunk(`{"role":"assistant","content":"It is "}`, ""))
			b.WriteString(chunk(`{"content":"3."}`, ""))
			b.WriteString(chunk(`{}`, "stop"))
		}
		b.WriteString(usage)
		b.WriteString("data: [DONE]\n\n")
		io.WriteString(w, b.String())
	}))
	t.Cleanup(srv.Close)
	return srv, &bodies
}

func TestOpenAIToolTurn(t *testing.T) {
	fake, bodies := fakeOpenAI(t)
	t.Setenv("OPENAI_API_KEY", "test")
	t.Setenv("OPENAI_BASE_URL", fake.URL)
	srv := httptest.NewServer(http.HandlerFunc(chat))
	defer srv.Close()
	got := post(t, srv.URL, `{"provider":"openai","messages":[{"role":"user","parts":[{"type":"text","text":"add 1 and 2"}]}]}`)
	_ = os.WriteFile("uistream/testdata/go-openai-tool-turn.sse", []byte(got), 0o644)
	for _, want := range []string{
		`{"type":"text-delta","id":"s0-text","delta":"Adding."}`,
		`{"type":"tool-input-start","toolCallId":"call_1","toolName":"add"}`,
		`{"type":"tool-input-available","toolCallId":"call_1","toolName":"add","input":{"a":1,"b":2}}`,
		`{"type":"tool-output-available","toolCallId":"call_1","output":{"sum":3}}`,
		`{"type":"text-delta","id":"s1-text","delta":"3."}`,
		`{"type":"finish","finishReason":"stop"}`,
		"data: [DONE]",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("stream lacks %s\n%s", want, got)
		}
	}
	if len(*bodies) != 2 {
		t.Fatalf("want 2 model calls, got %d", len(*bodies))
	}
	first := (*bodies)[0]
	if first["reasoning_effort"] != "none" || first["model"] != "gpt-5.6-luna" {
		t.Errorf("request: reasoning_effort %v model %v", first["reasoning_effort"], first["model"])
	}
	if so, _ := first["stream_options"].(map[string]any); so["include_usage"] != true {
		t.Errorf("stream_options %v", first["stream_options"])
	}
	msgs, _ := (*bodies)[1]["messages"].([]any)
	last, _ := msgs[len(msgs)-1].(map[string]any)
	if last["role"] != "tool" || last["tool_call_id"] != "call_1" {
		t.Errorf("second call does not carry the tool result: %v", last)
	}
	prev, _ := msgs[len(msgs)-2].(map[string]any)
	if _, ok := prev["tool_calls"]; !ok {
		t.Errorf("second call lacks the assistant tool call: %v", prev)
	}
}
