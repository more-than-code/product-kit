// Command record records live Claude Messages streams for the anthropic
// package's tests (testdata/anthropic). It runs real turns through the
// adapter and keeps each response body as the API sent it, with two changes
// that leave its meaning alone: each data line's JSON is compacted (the API
// pads some events with spaces), and every non-empty opaque value
// (signature, encrypted_content, encrypted_index) is shortened to "opaque".
//
// Run it where an API key is set, from this directory:
//
//	ANTHROPIC_API_KEY=... go run . -out ../../testdata/anthropic
//
// With PORT set it serves GET /record instead, which answers the same
// recordings as one JSON object (file name to stream), for a host that holds
// the key, such as a preview deployment.
//
// Refusal, context-window and paused streams cannot be asked for on purpose;
// those fixtures stay hand-written.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/llm/anthropic"
	"github.com/more-than-code/product-kit/server/uistream"
)

// The model and settings match newModel in anthropic_test.go.
const modelID = "claude-haiku-5-5"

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

// recording is one turn to record: its calls are saved as names[0],
// names[1], and so on.
type recording struct {
	names     []string
	prompt    string
	tools     []agent.Tool
	webSearch int64
	maxTokens int64
	effort    sdk.OutputConfigEffort
}

var recordings = []recording{
	// Medium effort, so the step thinks and the thinking block goes back.
	{names: []string{"tool-call", "answer"}, prompt: "Use the add tool to add 17 and 25, then say whether the sum is prime.", tools: []agent.Tool{add}, maxTokens: 16000, effort: sdk.OutputConfigEffortMedium},
	{names: []string{"web-search"}, prompt: "What is the latest Go release? Search the web once, then answer in one sentence.", webSearch: 2, maxTokens: 16000, effort: sdk.OutputConfigEffortLow},
	// Cut off inside the tool input.
	{names: []string{"max-tokens"}, prompt: "Call add with a = 123456789.123456789 and b = 987654321.987654321. Write no text first.", tools: []agent.Tool{add}, maxTokens: 40, effort: sdk.OutputConfigEffortLow},
}

// tee keeps a copy of every response body, in call order.
type tee struct {
	mu     sync.Mutex
	bodies []*bytes.Buffer
}

func (t *tee) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	buf := &bytes.Buffer{}
	t.mu.Lock()
	t.bodies = append(t.bodies, buf)
	t.mu.Unlock()
	res.Body = struct {
		io.Reader
		io.Closer
	}{io.TeeReader(res.Body, buf), res.Body}
	return res, nil
}

var opaque = regexp.MustCompile(`"(signature|encrypted_content|encrypted_index)":"[^"]+"`)

// scrub compacts each data line and shortens the opaque values.
func scrub(stream []byte) []byte {
	lines := strings.Split(string(stream), "\n")
	for i, l := range lines {
		data, ok := strings.CutPrefix(l, "data: ")
		if !ok {
			continue
		}
		var c bytes.Buffer
		if json.Compact(&c, []byte(data)) == nil {
			data = c.String()
		}
		lines[i] = "data: " + opaque.ReplaceAllString(data, `"$1":"opaque"`)
	}
	return []byte(strings.Join(lines, "\n"))
}

func record(ctx context.Context, key string) (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, rc := range recordings {
		t := &tee{}
		m := &anthropic.Model{
			Client: sdk.NewClient(option.WithAPIKey(key), option.WithMaxRetries(0),
				option.WithHTTPClient(&http.Client{Transport: t})),
			ModelID:          modelID,
			System:           "Answer briefly.",
			Effort:           rc.effort,
			MaxTokens:        rc.maxTokens,
			WebSearchMaxUses: rc.webSearch,
			Messages:         []sdk.MessageParam{sdk.NewUserMessage(sdk.NewTextBlock(rc.prompt))},
		}
		res := agent.Run(ctx, m, rc.tools, uistream.New(httptest.NewRecorder()), agent.Options{})
		if res.End != agent.EndFinish {
			return nil, fmt.Errorf("%s: turn ended %s: %v", rc.names[0], res.End, res.Err)
		}
		if len(t.bodies) > len(rc.names) {
			return nil, fmt.Errorf("%s: %d calls, want at most %d", rc.names[0], len(t.bodies), len(rc.names))
		}
		for i, b := range t.bodies {
			out[rc.names[i]+".sse"] = scrub(b.Bytes())
		}
		log.Printf("%s: %d calls, finish %s, usage %+v", rc.names[0], len(t.bodies), res.Finish, res.Usage)
	}
	return out, nil
}

func main() {
	dir := flag.String("out", "../../testdata/anthropic", "directory for the recorded streams")
	flag.Parse()
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		key = os.Getenv("KIT_ANTHROPIC_API_KEY")
	}
	if key == "" {
		log.Fatal("set ANTHROPIC_API_KEY")
	}
	if port := os.Getenv("PORT"); port != "" {
		http.HandleFunc("GET /record", func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
			defer cancel()
			files, err := record(ctx, key)
			if err != nil {
				log.Print(err)
				http.Error(w, "recording failed; see the log", http.StatusBadGateway)
				return
			}
			strs := make(map[string]string, 2*len(files))
			for k, v := range files {
				sum := sha256.Sum256(v)
				strs[k] = string(v)
				strs[k+".sha256"] = hex.EncodeToString(sum[:])
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(strs)
		})
		log.Fatal(http.ListenAndServe(":"+port, nil))
	}
	files, err := record(context.Background(), key)
	if err != nil {
		log.Fatal(err)
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(*dir, name), b, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
