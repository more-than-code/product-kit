package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func ev(typ, data string) string { return "event: " + typ + "\ndata: " + data + "\n\n" }

// fakeAnthropic replays a tool turn: thinking, text and an add call, then an answer.
func fakeAnthropic(t *testing.T) (*httptest.Server, *atomic.Int32, *[]map[string]any) {
	var calls atomic.Int32
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "text/event-stream")
		n := calls.Add(1)
		start := ev("message_start", `{"type":"message_start","message":{"id":"msg_`+fmt.Sprint(n)+`","type":"message","role":"assistant","model":"claude-haiku-5-5","content":[],"stop_reason":null,"usage":{"input_tokens":100,"output_tokens":0,"cache_read_input_tokens":80}}}`)
		var b strings.Builder
		b.WriteString(start)
		if n == 1 {
			b.WriteString(ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`))
			b.WriteString(ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Need the sum."}}`))
			b.WriteString(ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"sig"}}`))
			b.WriteString(ev("content_block_stop", `{"type":"content_block_stop","index":0}`))
			b.WriteString(ev("content_block_start", `{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`))
			b.WriteString(ev("content_block_delta", `{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Adding."}}`))
			b.WriteString(ev("content_block_stop", `{"type":"content_block_stop","index":1}`))
			b.WriteString(ev("content_block_start", `{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_1","name":"add","input":{}}}`))
			b.WriteString(ev("content_block_delta", `{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"a\":1,"}}`))
			b.WriteString(ev("content_block_delta", `{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"\"b\":2}"}}`))
			b.WriteString(ev("content_block_stop", `{"type":"content_block_stop","index":2}`))
			b.WriteString(ev("message_delta", `{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":30}}`))
		} else {
			b.WriteString(ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`))
			b.WriteString(ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"It is 3."}}`))
			b.WriteString(ev("content_block_stop", `{"type":"content_block_stop","index":0}`))
			b.WriteString(ev("message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":5}}`))
		}
		b.WriteString(ev("message_stop", `{"type":"message_stop"}`))
		io.WriteString(w, b.String())
	}))
	t.Cleanup(srv.Close)
	return srv, &calls, &bodies
}

func post(t *testing.T, url, body string) string {
	res, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 {
		t.Fatalf("status %d: %s", res.StatusCode, b)
	}
	return string(b)
}

func TestAnthropicToolTurn(t *testing.T) {
	fake, calls, bodies := fakeAnthropic(t)
	t.Setenv("ANTHROPIC_API_KEY", "test")
	t.Setenv("ANTHROPIC_BASE_URL", fake.URL)
	srv := httptest.NewServer(http.HandlerFunc(chat))
	defer srv.Close()
	got := post(t, srv.URL, `{"messages":[{"role":"user","parts":[{"type":"text","text":"add 1 and 2"}]}]}`)
	_ = os.WriteFile("uistream/testdata/go-anthropic-tool-turn.sse", []byte(got), 0o644)
	if calls.Load() != 2 {
		t.Fatalf("model calls = %d", calls.Load())
	}
	for _, want := range []string{
		`{"type":"reasoning-delta","id":"s0-0","delta":"Need the sum."}`,
		`{"type":"tool-input-available","toolCallId":"toolu_1","toolName":"add","input":{"a":1,"b":2}}`,
		`{"type":"tool-output-available","toolCallId":"toolu_1","output":{"sum":3}}`,
		`{"type":"text-delta","id":"s1-0","delta":"It is 3."}`,
		`{"type":"finish","finishReason":"stop"}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	// The second request carries the thinking block back unchanged and the tool result.
	second, _ := json.Marshal((*bodies)[1]["messages"])
	for _, want := range []string{`"signature":"sig"`, `"tool_use_id":"toolu_1"`, `"type":"thinking"`} {
		if !bytes.Contains(second, []byte(want)) {
			t.Errorf("second request lacks %s: %s", want, second)
		}
	}
	first, _ := json.Marshal((*bodies)[0])
	for _, want := range []string{`"type":"adaptive"`, `"display":"summarized"`, `"effort":"low"`, `"cache_control"`, `"eager_input_streaming":true`, `"web_search_20260318"`} {
		if !bytes.Contains(first, []byte(want)) {
			t.Errorf("first request lacks %s", want)
		}
	}
}

const turnID = "0d4b3a7e-1c2f-4e5a-9b8c-7d6e5f4a3b2c"

// TestStopEndsTurn: Stop mid-text ends the turn with abort; a later step never runs.
func TestStopEndsTurn(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/chat", chat)
	mux.HandleFunc("POST /api/chat/turns/{turn}/stop", stop)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	go func() {
		time.Sleep(700 * time.Millisecond)
		post(t, srv.URL+"/api/chat/turns/"+turnID+"/stop", "")
	}()
	started := time.Now()
	got := post(t, srv.URL+"/api/chat", `{"provider":"fake","fakeWords":40,"turnId":"`+turnID+`","messages":[{"role":"user","content":"hi"}]}`)
	_ = os.WriteFile("uistream/testdata/go-stopped.sse", []byte(got), 0o644)
	if time.Since(started) > 3*time.Second {
		t.Fatal("stop did not end the turn")
	}
	if !strings.HasSuffix(got, "data: {\"type\":\"abort\",\"reason\":\"stopped\"}\n\ndata: [DONE]\n\n") {
		t.Fatalf("stream end:\n%s", got)
	}
}

// TestDisconnectKeepsTurn: a client that leaves does not end the turn; it is saved.
func TestDisconnectKeepsTurn(t *testing.T) {
	var logs bytes.Buffer
	restore := captureLog(&logs)
	defer restore()
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chat(w, r)
		close(done)
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "POST", srv.URL, strings.NewReader(`{"provider":"fake","fakeWords":8,"messages":[{"role":"user","content":"hi"}]}`))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	bufio.NewReader(res.Body).ReadString('\n')
	cancel() // the client leaves after the first line
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("turn did not finish")
	}
	if !strings.Contains(logs.String(), `"end":"finish"`) || !strings.Contains(logs.String(), `"event":"turn.saved"`) {
		t.Fatalf("turn not saved as finished: %s", logs.String())
	}
}

// TestDeadlineEndsTurn: the server ends its own turn at the deadline with an abort part, and saves it.
func TestDeadlineEndsTurn(t *testing.T) {
	t.Setenv("TURN_DEADLINE_SECONDS", "1")
	var logs bytes.Buffer
	restore := captureLog(&logs)
	defer restore()
	srv := httptest.NewServer(http.HandlerFunc(chat))
	defer srv.Close()
	started := time.Now()
	got := post(t, srv.URL, `{"provider":"fake","fakeWords":40,"messages":[{"role":"user","content":"hi"}]}`)
	if d := time.Since(started); d < time.Second || d > 3*time.Second {
		t.Fatalf("turn took %s", d)
	}
	if !strings.HasSuffix(got, "data: {\"type\":\"abort\",\"reason\":\"deadline\"}\n\ndata: [DONE]\n\n") {
		t.Fatalf("stream end:\n%s", got)
	}
	if !strings.Contains(logs.String(), `"end":"deadline"`) {
		t.Fatalf("turn not saved as deadline: %s", logs.String())
	}
}
