package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/uistream"
)

// Call returns the text, the answering model and the usage, hands each
// delta to onText in order, sends no tools, and appends the reply.
func TestCall(t *testing.T) {
	p := &provider{files: []string{"answer"}}
	m := newModel(t, p)
	m.WebSearchMaxUses = 2
	m.Messages = []sdk.MessageParam{sdk.NewUserMessage(
		sdk.NewImageBlockBase64("image/png", "aW1n"),
		sdk.NewTextBlock("what is 6 times 7?"),
	)}
	var deltas []string
	r, err := m.Call(context.Background(), func(d string) { deltas = append(deltas, d) })
	if err != nil {
		t.Fatal(err)
	}
	const want = "The sum is 42. It is not prime, because it is divisible by 2, 3, 6, 7, 14, and 21."
	if r.Text != want || strings.Join(deltas, "") != want || len(deltas) != 8 {
		t.Errorf("text %q, deltas %q", r.Text, deltas)
	}
	if r.Finish != uistream.FinishStop || r.Refused || r.CutOff || r.Model != "claude-haiku-5-5" {
		t.Errorf("reply = %+v", r)
	}
	if r.Usage != (agent.Usage{InputTokens: 498, OutputTokens: 41}) {
		t.Errorf("usage = %+v", r.Usage)
	}
	body := jsonOf(p.bodies[0])
	for _, want := range []string{
		`"thinking":{"display":"summarized","type":"adaptive"}`,
		`"output_config":{"effort":"low"}`,
		`"max_tokens":16000`,
		`"stream":true`,
		`"source":{"data":"aW1n","media_type":"image/png","type":"base64"}`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("request lacks %s:\n%s", want, body)
		}
	}
	if _, ok := p.bodies[0]["tools"]; ok {
		t.Errorf("Call sent tools:\n%s", body)
	}
	if strings.Contains(body, "fallbacks") || strings.Contains(p.headers[0].Get("anthropic-beta"), "fallback") {
		t.Errorf("fallbacks sent without Fallbacks:\n%s", body)
	}
	if len(m.Messages) != 2 {
		t.Errorf("conversation has %d messages, want 2", len(m.Messages))
	}
	// onText may be nil.
	m = newModel(t, &provider{files: []string{"answer"}})
	if r, err := m.Call(context.Background(), nil); err != nil || r.Text != want {
		t.Errorf("nil onText: %+v, %v", r, err)
	}
}

// Call is a one-shot call: it sends no cache mark for the conversation or
// for System, so a prompt that is never read back is not billed as a cache
// write. A SystemBlock that sets Cache keeps its mark, for a prefix that
// many calls share.
func TestCallNoCacheMarks(t *testing.T) {
	p := &provider{files: []string{"answer", "answer"}}
	m := newModel(t, p)
	m.System = "write a short recap"
	m.Messages = []sdk.MessageParam{sdk.NewUserMessage(sdk.NewTextBlock("hi"))}
	if _, err := m.Call(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if body := jsonOf(p.bodies[0]); strings.Contains(body, "cache_control") {
		t.Errorf("Call sent a cache mark:\n%s", body)
	}
	m.System = ""
	m.SystemBlocks = []SystemBlock{{Text: "shared rules", Cache: true}, {Text: "this learner"}}
	if _, err := m.Call(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.bodies[1]["cache_control"]; ok {
		t.Errorf("Call sent the conversation's cache mark:\n%s", jsonOf(p.bodies[1]))
	}
	const want = `[{"cache_control":{"type":"ephemeral"},"text":"shared rules","type":"text"},{"text":"this learner","type":"text"}]`
	if got := jsonOf(p.bodies[1]["system"]); got != want {
		t.Errorf("system = %s", got)
	}
}

func TestCallFinishes(t *testing.T) {
	for _, c := range []struct {
		file, finish string
		refused      bool
	}{
		{"max-tokens", uistream.FinishLength, false},
		{"context-window", uistream.FinishLength, false},
		{"refusal", FinishContentFilter, true},
	} {
		m := newModel(t, &provider{files: []string{c.file}})
		m.RefusalText = "Not this one." // not used by Call
		r, err := m.Call(context.Background(), nil)
		if err != nil || r.Finish != c.finish || r.Refused != c.refused || strings.Contains(r.Text, "Not this one.") {
			t.Errorf("%s: %+v, %v", c.file, r, err)
		}
	}
}

// A call cut off mid-stream reports CutOff, the bytes it streamed and the
// input count it had.
func TestCallCutOff(t *testing.T) {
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
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	r, err := m.Call(ctx, nil)
	if !errors.Is(err, context.Canceled) || !r.CutOff || r.Bytes != int64(len(r.Text)) || r.Bytes == 0 || r.Usage.InputTokens != 498 || r.Model != "claude-haiku-5-5" {
		t.Fatalf("reply %+v, err %v", r, err)
	}
	if len(m.Messages) != 1 {
		t.Errorf("a cut-off reply was appended")
	}
}

func TestFallbacksSent(t *testing.T) {
	for _, c := range []struct {
		model string
		sent  bool
	}{
		{"claude-sonnet-5-5", true},
		{"claude-opus-5-5", true},
		{"claude-haiku-5-5", false},
	} {
		// Both the agent step and Call send it.
		p := &provider{files: []string{"answer", "answer"}}
		m := newModel(t, p)
		m.ModelID, m.Fallbacks = c.model, true
		turn(t, m, nil, agent.Options{})
		if _, err := m.Call(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
		for i := range 2 {
			beta := strings.Join(p.headers[i].Values("anthropic-beta"), ",")
			got := p.bodies[i]["fallbacks"] == "default" && strings.Contains(beta, "server-side-fallback-2026-07-01")
			if got != c.sent {
				t.Errorf("%s call %d: fallbacks %v, beta %q", c.model, i, p.bodies[i]["fallbacks"], beta)
			}
		}
	}
}

// A fallback before any output: the answering model is the fallback's and
// the fallback block goes back where it was.
func TestCallFallbackBeforeOutput(t *testing.T) {
	m := newModel(t, &provider{files: []string{"fallback-before-output"}})
	m.ModelID, m.Fallbacks = "claude-sonnet-5-5", true
	r, err := m.Call(context.Background(), nil)
	if err != nil || r.Text != `{"title":"Greetings"}` || r.Model != "claude-sonnet-5" || r.Finish != uistream.FinishStop || r.Usage.InputTokens != 90 {
		t.Fatalf("reply %+v, err %v", r, err)
	}
	reply := jsonOf(m.Messages[1])
	if !strings.Contains(reply, `[{"type":"fallback","from":{"model":"claude-sonnet-5-5"},"to":{"model":"claude-sonnet-5"}},{"text"`) {
		t.Errorf("fallback block not kept:\n%s", reply)
	}
}

// A fallback mid-stream: the partial text stays and the continuation
// follows it; the tool call before the boundary is not run and its part is
// closed; the thinking and the call before the boundary do not go back; the
// answering model is the fallback's.
func TestFallbackMidStream(t *testing.T) {
	ran := false
	tool := add
	tool.Run = func(context.Context, json.RawMessage) (any, error) { ran = true; return nil, nil }
	m := newModel(t, &provider{files: []string{"fallback-mid-stream"}})
	m.ModelID, m.Fallbacks = "claude-sonnet-5-5", true
	out, got := turn(t, m, []agent.Tool{tool}, agent.Options{})
	if ran || out.End != agent.EndFinish || out.Finish != uistream.FinishStop || out.Steps != 1 || out.Calls[0].Model != "claude-sonnet-5" {
		t.Fatalf("ran %v, outcome %+v", ran, out)
	}
	for _, want := range []string{
		`"delta":"Partial "`,
		`"delta":"and the rest."`,
		`{"type":"tool-output-error","toolCallId":"toolu_f","errorText":"not run: the answer moved to another model"}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("stream lacks %s:\n%s", want, got)
		}
	}
	reply := jsonOf(m.Messages[1])
	if strings.Contains(reply, `"thinking"`) || strings.Contains(reply, "toolu_f") {
		t.Errorf("blocks before the boundary went back:\n%s", reply)
	}
	for _, want := range []string{`"text":"Partial "`, `"type":"fallback"`, `"text":"and the rest."`} {
		if !strings.Contains(reply, want) {
			t.Errorf("reply lacks %s:\n%s", want, reply)
		}
	}
	if i, j := strings.Index(reply, `"type":"fallback"`), strings.Index(reply, "and the rest."); i > j {
		t.Errorf("fallback block moved:\n%s", reply)
	}

	m = newModel(t, &provider{files: []string{"fallback-mid-stream"}})
	r, err := m.Call(context.Background(), nil)
	if err != nil || r.Text != "Partial and the rest." || r.Model != "claude-sonnet-5" {
		t.Errorf("Call: %+v, %v", r, err)
	}
}

// With RefusalText, a refused step ends with that text and content-filter.
func TestRefusalText(t *testing.T) {
	m := newModel(t, &provider{files: []string{"refusal"}})
	m.RefusalText = "I can't help with that."
	out, got := turn(t, m, []agent.Tool{add}, agent.Options{})
	if out.End != agent.EndFinish || out.Finish != FinishContentFilter {
		t.Fatalf("outcome = %+v", out)
	}
	const tail = "data: {\"type\":\"text-start\",\"id\":\"s0-refusal\"}\n\n" +
		"data: {\"type\":\"text-delta\",\"id\":\"s0-refusal\",\"delta\":\"I can't help with that.\"}\n\n" +
		"data: {\"type\":\"text-end\",\"id\":\"s0-refusal\"}\n\n" +
		"data: {\"type\":\"finish-step\"}\n\n" +
		"data: {\"type\":\"finish\",\"finishReason\":\"content-filter\"}\n\ndata: [DONE]\n\n"
	if !strings.HasSuffix(got, tail) {
		t.Errorf("stream end:\n%s", got)
	}
}

// SystemBlocks go out in order, with a cache mark only on the blocks that
// ask for one.
func TestSystemBlocks(t *testing.T) {
	p := &provider{files: []string{"answer", "answer"}}
	m := newModel(t, p)
	m.System = ""
	m.SystemBlocks = []SystemBlock{
		{Text: "persona and tool rules", Cache: true},
		{Text: "stickers and learner", Cache: true},
		{Text: "this turn's lines"},
	}
	turn(t, m, nil, agent.Options{})
	if _, err := m.Call(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	const want = `[{"cache_control":{"type":"ephemeral"},"text":"persona and tool rules","type":"text"},{"cache_control":{"type":"ephemeral"},"text":"stickers and learner","type":"text"},{"text":"this turn's lines","type":"text"}]`
	for i := range 2 {
		if got := jsonOf(p.bodies[i]["system"]); got != want {
			t.Errorf("call %d system = %s", i, got)
		}
	}
}

func TestSystemBlocksRefused(t *testing.T) {
	both := newModel(t, &provider{})
	both.SystemBlocks = []SystemBlock{{Text: "x"}}
	four := newModel(t, &provider{})
	four.System = ""
	for range 4 {
		four.SystemBlocks = append(four.SystemBlocks, SystemBlock{Text: "x", Cache: true})
	}
	for name, m := range map[string]*Model{"both": both, "four cached": four} {
		if _, err := m.Call(context.Background(), nil); err == nil {
			t.Errorf("%s: Call ran", name)
		}
		if out, _ := turn(t, m, nil, agent.Options{}); out.End != agent.EndError {
			t.Errorf("%s: turn = %+v", name, out)
		}
	}
}
