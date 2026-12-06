package mcpkit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type userKey struct{}

// testServer is a product in miniature: a guard puts the caller (from a test
// header) in the context, and Bind gives each caller a tool of its own.
func testServer(t *testing.T, opt Options) *httptest.Server {
	t.Helper()
	bind := func(r *http.Request, s *sdk.Server) (Caller, bool) {
		u, _ := r.Context().Value(userKey{}).(string)
		if u == "" {
			return Caller{}, false
		}
		sdk.AddTool(s, &sdk.Tool{Name: "only_" + u}, func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, any, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "hi " + u}}}, nil, nil
		})
		sdk.AddTool(s, &sdk.Tool{Name: "fails"}, func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, any, error) {
			return nil, nil, errors.New("nope")
		})
		return Caller{UserID: u, ClientID: "mcl_" + u}, true
	}
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if u := r.Header.Get("X-Test-User"); u != "" {
				r = r.WithContext(context.WithValue(r.Context(), userKey{}, u))
			}
			next.ServeHTTP(w, r)
		})
	}
	if opt.Implementation == nil {
		opt.Implementation = &sdk.Implementation{Name: "test", Title: "Test", Version: "v1"}
	}
	ts := httptest.NewServer(guard(NewHandler(opt, bind)))
	t.Cleanup(ts.Close)
	return ts
}

type headerRT struct{ user string }

func (h headerRT) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Test-User", h.user)
	return http.DefaultTransport.RoundTrip(r)
}

func connect(t *testing.T, url, user string) *sdk.ClientSession {
	t.Helper()
	c := sdk.NewClient(&sdk.Implementation{Name: "client", Version: "v1"}, nil)
	cs, err := c.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint:   url,
		HTTPClient: &http.Client{Transport: headerRT{user}},
	}, nil)
	if err != nil {
		t.Fatalf("connect as %q: %v", user, err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func toolNames(t *testing.T, cs *sdk.ClientSession) []string {
	t.Helper()
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
	}
	slices.Sort(names)
	return names
}

// Each request gets its own server: two callers never see each other's tools,
// and the server carries the product's name and instructions.
func TestNewHandlerPerRequestServer(t *testing.T) {
	ts := testServer(t, Options{Instructions: "Use the tools."})
	alice, bob := connect(t, ts.URL, "alice"), connect(t, ts.URL, "bob")

	if got := toolNames(t, alice); !slices.Equal(got, []string{"fails", "only_alice"}) {
		t.Errorf("alice sees %v", got)
	}
	if got := toolNames(t, bob); !slices.Equal(got, []string{"fails", "only_bob"}) {
		t.Errorf("bob sees %v", got)
	}
	if _, err := alice.CallTool(context.Background(), &sdk.CallToolParams{Name: "only_bob"}); err == nil {
		t.Error("alice called bob's tool")
	}
	init := alice.InitializeResult()
	if init.ServerInfo.Name != "test" || init.ServerInfo.Title != "Test" || init.Instructions != "Use the tools." {
		t.Errorf("initialize = %+v %q", init.ServerInfo, init.Instructions)
	}
}

// The call log gets one record per request with the method, tool, outcome
// and caller.
func TestNewHandlerCallLog(t *testing.T) {
	var rec recorder
	ts := testServer(t, Options{Log: rec.log})
	cs := connect(t, ts.URL, "alice")
	ctx := context.Background()

	if _, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "only_alice"}); err != nil {
		t.Fatal(err)
	}
	res, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "fails"})
	if err != nil || !res.IsError {
		t.Fatalf("fails: %+v %v", res, err)
	}
	if _, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "no such\ttool"}); err == nil {
		t.Fatal("unknown tool: no error")
	}

	var got []string
	for _, c := range rec.all() {
		if c.Method != "tools/call" {
			continue
		}
		wantStatus := 200
		if c.Tool == "?" {
			wantStatus = 400 // the SDK answers an unknown tool with HTTP 400
		}
		if c.Status != wantStatus || c.UserID != "alice" || c.ClientID != "mcl_alice" || c.RequestBytes == 0 || c.ResponseBytes == 0 || c.Slow {
			t.Errorf("record = %+v", c)
		}
		got = append(got, c.Tool+" "+c.Outcome)
	}
	want := []string{"only_alice ok", "fails tool_error", "? error:-32602"}
	if !slices.Equal(got, want) {
		t.Errorf("tools/call records = %q, want %q", got, want)
	}
}

// Extra middleware runs inside the call log, so the log sees what it returns.
func TestNewHandlerMiddleware(t *testing.T) {
	var rec recorder
	var seen []string
	deny := func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			seen = append(seen, method)
			if method == "tools/call" {
				return nil, errors.New("denied")
			}
			return next(ctx, method, req)
		}
	}
	ts := testServer(t, Options{Log: rec.log, Middleware: []sdk.Middleware{deny}})
	cs := connect(t, ts.URL, "alice")
	if _, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "only_alice"}); err == nil {
		t.Fatal("middleware did not run")
	}
	if !slices.Contains(seen, "tools/call") {
		t.Errorf("middleware saw %v", seen)
	}
	calls := rec.all()
	last := calls[len(calls)-1]
	if last.Method != "tools/call" || !strings.HasPrefix(last.Outcome, "error") {
		t.Errorf("last record = %+v", last)
	}
}

// Without a caller the request gets no server: 400, logged as refused.
func TestNewHandlerNoCaller(t *testing.T) {
	var rec recorder
	ts := testServer(t, Options{Log: rec.log})
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	req, _ := http.NewRequest("POST", ts.URL, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d", resp.StatusCode)
	}
	calls := rec.all()
	if len(calls) != 1 || calls[0].Outcome != "-" || calls[0].Status != 400 || calls[0].UserID != "-" {
		t.Errorf("calls = %+v", calls)
	}
}

// MaxBodyBytes caps a request's body.
func TestNewHandlerMaxBody(t *testing.T) {
	ts := testServer(t, Options{MaxBodyBytes: 64})
	req, _ := http.NewRequest("POST", ts.URL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"x":"`+strings.Repeat("a", 100)+`"}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("X-Test-User", "alice")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d", resp.StatusCode)
	}
}
