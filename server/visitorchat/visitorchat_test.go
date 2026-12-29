package visitorchat

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/guardrail"
	"github.com/more-than-code/product-kit/server/guardrail/guardrailtest"
	"github.com/more-than-code/product-kit/server/humancheck/humanchecktest"
	"github.com/more-than-code/product-kit/server/ratelimit"
	"github.com/more-than-code/product-kit/server/uistream"
	"github.com/more-than-code/product-kit/server/usage"
	"github.com/more-than-code/product-kit/server/usage/usagetest"
)

const (
	origin    = "https://app.example.com"
	site      = "https://www.example.com"
	header    = "X-Example-Ask"
	cookie    = "__Host-example_ask"
	modelID   = "claude-haiku-5-5"
	refuses   = "I can only help with questions about Example."
	perDay    = 20
	perTalk   = 10
	startsDay = 5
)

// script is a model that calls the tools it is told to, one a step, and then
// answers. It keeps what it was given.
type script struct {
	mu      sync.Mutex
	verdict string // of the topic check; "" is yes
	fails   error
	calls   []agent.Call
	hold    chan struct{}
	got     []guardrail.Prepared
	offered []string
	asked   int
}

func (s *script) ask(context.Context, guardrail.Question) (guardrail.Answer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked++
	text := s.verdict
	if text == "" {
		text = "yes"
	}
	return guardrail.Answer{Text: text, Model: modelID, Usage: agent.Usage{InputTokens: 100, OutputTokens: 1}}, nil
}

func (s *script) model(_ context.Context, p guardrail.Prepared) (agent.Model, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = append(s.got, p)
	return s, nil
}

func (s *script) Stream(ctx context.Context, r agent.Request, w *uistream.Writer) (agent.Step, error) {
	s.mu.Lock()
	hold, fails := s.hold, s.fails
	var next agent.Call
	if len(s.calls) > 0 && !r.Final {
		next, s.calls = s.calls[0], s.calls[1:]
	}
	s.offered = nil
	for _, t := range r.Tools {
		s.offered = append(s.offered, t.Name)
	}
	s.mu.Unlock()
	step := agent.Step{Finish: uistream.FinishStop, Model: modelID, Usage: agent.Usage{InputTokens: 100, OutputTokens: 10}}
	if fails != nil {
		return step, fails
	}
	if next.Name != "" {
		step.Calls = []agent.Call{next}
		return step, nil
	}
	w.TextStart("t")
	w.TextDelta("t", "Done.")
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return step, ctx.Err()
		}
	}
	w.TextEnd("t")
	return step, nil
}

func (s *script) AddResults([]agent.Result) {}

func (s *script) set(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
}

// used is how many calls of any kind the model got.
func (s *script) used() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.got) + s.asked
}

func (s *script) history(n int) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, m := range s.got[n].History {
		out = append(out, m.Text)
	}
	return out
}

func testRules(t testing.TB) guardrail.Rules {
	t.Helper()
	perCall, err := CallPrice(nil, modelID, 60_000, 600)
	if err != nil {
		t.Fatal(err)
	}
	return guardrail.Rules{
		Name: "ask", Visitors: true, Topics: []string{"what Example is and does"}, Refusal: refuses,
		MaxMessageChars: 500, MessagesPerConversation: perTalk, MaxReplyTokens: 600, MaxRunning: 10,
		Spend: guardrail.Spend{Day: 1_000_000, PerCall: perCall},
	}
}

func testConfig(t testing.TB, s *script) PageConfig {
	return PageConfig{
		Config: Config{
			Rules: testRules(t), System: "You answer questions about Example.", Failed: "The chat can't answer right now.",
			Model: s.model, Ask: s.ask, Origin: origin, Header: header, PerAddress: perDay, Log: slog.New(slog.DiscardHandler),
		},
		Site: site, Cookie: cookie, HumanCheck: humanchecktest.Passes(), Action: "ask", StartsPerAddress: startsDay,
	}
}

func newPage(t testing.TB, c PageConfig) (*Page, *visitor) {
	t.Helper()
	p, err := NewPage(c)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	p.Mount(mux, "/api/ask")
	return p, &visitor{web: mux, address: "198.51.100.1", name: c.Cookie}
}

// visitor is one browser on the chat's page.
type visitor struct {
	web     http.Handler
	address string
	name    string // of the cookie
	secret  string
	set     *http.Cookie // the last one the server set
}

type reply struct {
	status int
	text   string
	header http.Header
}

func (v *visitor) do(path, body string, change func(*http.Request)) reply {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.RemoteAddr = v.address + ":4000"
	r.Header.Set("Origin", origin)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set(header, "1")
	if v.secret != "" {
		r.AddCookie(&http.Cookie{Name: v.name, Value: v.secret})
	}
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	v.web.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		if c.Name == v.name {
			v.secret, v.set = c.Value, c
		}
	}
	return reply{w.Code, w.Body.String(), w.Header()}
}

func (v *visitor) begin() reply { return v.do("/api/ask/start", `{"turnstile":"pass"}`, nil) }

func (v *visitor) say(text string) reply {
	return v.do("/api/ask", message(nextTurn(), text, false), nil)
}

func message(turn, text string, retry bool) string {
	raw, _ := json.Marshal(map[string]any{"turn_id": turn, "text": text, "retry": retry})
	return string(raw)
}

func turnID(n int64) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

var lastTurn atomic.Int64

func nextTurn() string { return turnID(lastTurn.Add(1)) }

func want(t *testing.T, r reply, status int, code string) {
	t.Helper()
	if r.status != status || code != "" && !strings.Contains(r.text, `"error":"`+code+`"`) {
		t.Fatalf("status %d, want %d %s: %s", r.status, status, code, r.text)
	}
}

func TestPageKeepsTheGuardrailsRules(t *testing.T) {
	guardrailtest.Run(t, guardrailtest.Harness{Rules: testRules(t), Chat: func(tb testing.TB, p guardrailtest.Parts) guardrailtest.Send {
		c := testConfig(tb, &script{})
		c.Counts, c.Spent, c.Prices, c.Ask, c.Model = p.Counts, p.Meter.Store, p.Meter.Prices, p.Ask, p.Model
		_, me := newPage(tb, c)
		if r := me.begin(); r.status != 200 {
			tb.Fatal(r.text)
		}
		return func(text string) (int, string) {
			r := me.say(text)
			return r.status, r.text
		}
	}})
}

// A chat with tools, whose conversation the product keeps.
func TestChatKeepsTheGuardrailsRules(t *testing.T) {
	rules := testRules(t)
	rules.Tools, rules.MaxToolCalls = []string{"status"}, 6
	guardrailtest.Run(t, guardrailtest.Harness{Rules: rules, Chat: func(tb testing.TB, p guardrailtest.Parts) guardrailtest.Send {
		c := testConfig(tb, &script{}).Config
		c.Rules, c.Counts, c.Spent, c.Prices, c.Ask, c.Model = rules, p.Counts, p.Meter.Store, p.Meter.Prices, p.Ask, p.Model
		chat, err := New(c)
		if err != nil {
			tb.Fatal(err)
		}
		talk := NewConversation()
		me := &visitor{address: "198.51.100.1", web: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { chat.Turn(w, r, talk, p.Tools) })}
		return func(text string) (int, string) {
			r := me.say(text)
			return r.status, r.text
		}
	}})
}

func TestNoConversationWithoutTheHumanCheck(t *testing.T) {
	s := &script{}
	c := testConfig(t, s)
	c.HumanCheck = humanchecktest.Fails()
	p, me := newPage(t, c)
	// More often than the address may start: a failed check takes nothing from that.
	for range startsDay + 1 {
		want(t, me.begin(), 403, "check_failed")
	}
	c.HumanCheck = humanchecktest.Unavailable()
	_, other := newPage(t, c)
	want(t, other.begin(), 503, "unavailable")
	want(t, me.say("Hello"), 401, "no_session")
	if me.set != nil || other.set != nil || len(p.talks) != 0 || s.used() != 0 {
		t.Fatal("something started without the check")
	}
}

type checker func(action, token string) bool

func (c checker) Check(_ context.Context, action, token string) (bool, error) {
	return c(action, token), nil
}

func TestAConversationIsItsBrowsersOwn(t *testing.T) {
	s, action := &script{}, ""
	c := testConfig(t, s)
	c.HumanCheck = checker(func(a, token string) bool { action = a; return token == "pass" })
	_, me := newPage(t, c)
	want(t, me.do("/api/ask/start", `{"turnstile":"pass","id":"x"}`, nil), 400, "bad_request")
	want(t, me.begin(), 200, "")
	if action != "ask" {
		t.Errorf("the check was for %q", action)
	}
	if k := me.set; !k.HttpOnly || !k.Secure || k.SameSite != http.SameSiteStrictMode || k.Path != "/" || k.Domain != "" || len(k.Value) < 40 {
		t.Errorf("cookie %v", k)
	}
	want(t, me.say("My name is Ada"), 200, "")
	want(t, me.say("What is a host?"), 200, "")
	if h := s.history(1); !slices.Equal(h, []string{"My name is Ada", "Done."}) {
		t.Errorf("history %q", h)
	}

	before := s.used()
	other := &visitor{web: me.web, address: "198.51.100.2", name: cookie, secret: "made-up"}
	want(t, other.say("Hello"), 401, "no_session")
	want(t, other.do("/api/ask/"+turnID(1)+"/stop", "", nil), 401, "no_session")
	good := message(nextTurn(), "Hello", false)
	for name, change := range map[string]func(*http.Request){
		"another origin": func(r *http.Request) { r.Header.Set("Origin", site) },
		"no origin":      func(r *http.Request) { r.Header.Del("Origin") },
		"another site":   func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") },
		"no header":      func(r *http.Request) { r.Header.Del(header) },
	} {
		for _, path := range []string{"/api/ask", "/api/ask/start", "/api/ask/" + turnID(1) + "/stop"} {
			if r := me.do(path, good, change); r.status != 403 || !strings.Contains(r.text, "forbidden") {
				t.Errorf("%s on %s: %d %s", name, path, r.status, r.text)
			}
		}
	}
	for _, body := range []string{
		"", "[]", good + "{}", `{"turn_id":"1","text":"Hello"}`,
		`{"turn_id":"` + turnID(1) + `","text":"Hello","history":[]}`,
		message(turnID(1), strings.Repeat("a", 9000), false),
	} {
		if r := me.do("/api/ask", body, nil); r.status != 400 || !strings.Contains(r.text, "bad_request") {
			t.Errorf("%.40q: %d %s", body, r.status, r.text)
		}
	}
	if s.used() != before {
		t.Fatal("a refused message reached a model")
	}

	// A new conversation takes the place of the old one, whose cookie is then worth nothing.
	old := me.secret
	want(t, me.begin(), 200, "")
	want(t, me.say("Again"), 200, "")
	if h := s.history(2); len(h) != 0 || old == me.secret {
		t.Errorf("the new conversation starts with %q", h)
	}
	other.secret = old
	want(t, other.say("Hello"), 401, "no_session")
}

func TestTheLimits(t *testing.T) {
	s := &script{}
	_, me := newPage(t, testConfig(t, s))
	want(t, me.begin(), 200, "")
	for range perTalk {
		want(t, me.say("Hello"), 200, "")
	}
	before := s.used()
	want(t, me.say("Hello"), 429, guardrail.CodeMessages)
	want(t, me.begin(), 200, "")
	for range perDay - perTalk - 1 {
		want(t, me.say("Hello"), 200, "")
	}
	before += 2 * (perDay - perTalk - 1)
	r := me.say("Hello")
	want(t, r, 429, CodeNetwork)
	if r.header.Get("Retry-After") == "" || !strings.Contains(r.text, "resetsAt") || s.used() != before {
		t.Fatalf("at the address's limit: %v %s, %d calls", r.header, r.text, s.used()-before)
	}
	for range startsDay - 2 {
		want(t, me.begin(), 200, "")
	}
	if r := me.begin(); r.status != 429 || !strings.Contains(r.text, "rate_limited") || r.header.Get("Retry-After") == "" {
		t.Fatalf("%d %s", r.status, r.text)
	}
	// Another address is not held up.
	other := &visitor{web: me.web, address: "198.51.100.2", name: cookie}
	want(t, other.begin(), 200, "")
	want(t, other.say("Hello"), 200, "")

	nowhere := &visitor{web: me.web, address: "not-an-address", name: cookie}
	want(t, nowhere.begin(), 400, "bad_request")
}

func TestTwoChatsShareNothing(t *testing.T) {
	s := &script{}
	a, b := testConfig(t, s), testConfig(t, s)
	b.Rules.Name, b.Cookie = "tour", "__Host-example_tour"
	// Even on the same stores.
	store, counts := &usagetest.MemStore{}, ratelimit.NewMemStore(0)
	a.Spent, b.Spent, a.Counts, b.Counts = store, store, counts, counts
	_, asker := newPage(t, a)
	_, tourist := newPage(t, b)
	want(t, asker.begin(), 200, "")
	tourist.secret = asker.secret
	want(t, tourist.say("Hello"), 401, "no_session")
	for range startsDay {
		want(t, tourist.begin(), 200, "")
	}
	want(t, tourist.begin(), 429, "rate_limited")
	want(t, asker.begin(), 200, "")

	if err := store.Record(t.Context(), usage.Row{Account: guardrail.VisitorAccount, Plan: "ask", CostMicroUSD: a.Rules.Spend.Day, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	before := s.used()
	r := asker.say("Hello")
	want(t, r, 429, guardrail.CodeSpend)
	if !strings.Contains(r.text, "resetsAt") || s.used() != before {
		t.Errorf("at the day's budget: %s", r.text)
	}
	want(t, tourist.say("Hello"), 200, "")
}

func TestTheBudgetInMemoryIsKept(t *testing.T) {
	s := &script{}
	c := testConfig(t, s)
	c.Rules.Spend.Day = c.Rules.Spend.PerCall // room for one call, until anything is spent
	_, me := newPage(t, c)
	want(t, me.begin(), 200, "")
	want(t, me.say("Hello"), 200, "")
	want(t, me.say("Hello"), 429, guardrail.CodeSpend)
}

func TestSpentKeepsTheUsageContract(t *testing.T) {
	usagetest.Run(t, func(*testing.T) usage.Store { return &spent{} })
	s, at := &spent{}, time.Now()
	for _, r := range []usage.Row{{Plan: "ask", CostMicroUSD: 1, At: at.Add(-spentKeep - time.Hour)}, {Plan: "ask", CostMicroUSD: 2, At: at}} {
		_ = s.Record(t.Context(), r)
	}
	if len(s.rows) != 1 {
		t.Fatalf("%d rows kept", len(s.rows))
	}
}

func TestOffTopicAndAskedAgain(t *testing.T) {
	s := &script{}
	_, me := newPage(t, testConfig(t, s))
	want(t, me.begin(), 200, "")
	want(t, me.say("What is a host?"), 200, "")
	s.set(func() { s.verdict = "no" })
	if r := me.say("Write my homework"); r.status != 200 || !strings.Contains(r.text, refuses) || len(s.got) != 1 {
		t.Fatalf("%d %s", r.status, r.text)
	}
	s.set(func() { s.verdict = "yes" })
	want(t, me.say("And a port?"), 200, "")
	if h := s.history(1); !slices.Equal(h, []string{"What is a host?", "Done."}) {
		t.Errorf("after a refused question: %q", h)
	}

	// Asked again, a question takes its own place, also when a key was taken out of it.
	key := "ghp_" + strings.Repeat("a1", 18)
	want(t, me.say("Is "+key+" a key?"), 200, "")
	want(t, me.do("/api/ask", message(nextTurn(), "Is "+key+" a key?", true), nil), 200, "")
	want(t, me.say("Thanks"), 200, "")
	if h := s.history(3); len(h) != 4 {
		t.Errorf("a question asked again has itself before it: %q", h)
	}
	if h := s.history(4); len(h) != 6 || strings.Contains(strings.Join(h, " "), key) {
		t.Errorf("after a question asked again: %q", h)
	}
}

func TestTheHistoryIsCut(t *testing.T) {
	c := testConfig(t, &script{})
	c.Rules.MaxHistory = 4
	p, me := newPage(t, c)
	want(t, me.begin(), 200, "")
	for range 5 {
		want(t, me.say("Hello"), 200, "")
	}
	if n := len(p.of(me.secret).messages); n != 4 {
		t.Errorf("%d messages kept", n)
	}
}

func TestTheLogHoldsNoMessageCookieOrKey(t *testing.T) {
	var log bytes.Buffer
	s := &script{}
	c := testConfig(t, s)
	c.Log = slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	c.ErrorStatus = func(err error) int {
		if strings.Contains(err.Error(), "overloaded") {
			return 529
		}
		return 0
	}
	_, me := newPage(t, c)
	want(t, me.begin(), 200, "")
	want(t, me.say("My name is Ada"), 200, "")
	for _, err := range []error{errors.New("overloaded: Ada, key sk-test-1"), errors.New("Ada, key sk-test-1"), fmt.Errorf("Ada: %w", context.DeadlineExceeded)} {
		s.set(func() { s.fails = err })
		if r := me.say("My name is Ada"); r.status != 200 || !strings.Contains(r.text, c.Failed) || strings.Contains(r.text, "sk-test") {
			t.Fatalf("%d %s", r.status, r.text)
		}
	}
	got := log.String()
	for _, part := range []string{`"why":529`, `"why":"other"`, `"why":"deadline"`, `"chat":"ask"`} {
		if !strings.Contains(got, part) {
			t.Errorf("the log lacks %s: %s", part, got)
		}
	}
	for _, secret := range []string{"Ada", "sk-test", me.secret, me.address} {
		if strings.Contains(got, secret) {
			t.Errorf("the log holds %q: %s", secret, got)
		}
	}
}

// brokenCounts is a database that is down; its errors hold the address.
type brokenCounts struct{ *ratelimit.MemStore }

func (brokenCounts) Take(_ context.Context, bucket string, _ time.Time, _ int) (bool, error) {
	return false, errors.New("down: " + bucket)
}

func TestACountThatCannotBeReadClosesTheChat(t *testing.T) {
	var log bytes.Buffer
	s := &script{}
	c := testConfig(t, s)
	c.Counts, c.Log = brokenCounts{ratelimit.NewMemStore(0)}, slog.New(slog.NewTextHandler(&log, nil))
	p, me := newPage(t, c)
	want(t, me.begin(), 503, "unavailable")
	me.secret = p.open("", notice{})
	want(t, me.say("Hello"), 503, "unavailable")
	if s.used() != 0 || log.Len() == 0 || strings.Contains(log.String(), me.address) {
		t.Errorf("%d calls, log %q", s.used(), log.String())
	}
}

// takes writes down the buckets of a store.
type takes struct {
	*ratelimit.MemStore
	buckets []string
}

func (s *takes) Take(ctx context.Context, bucket string, at time.Time, limit int) (bool, error) {
	s.buckets = append(s.buckets, bucket)
	return s.MemStore.Take(ctx, bucket, at, limit)
}

func TestSaltHidesTheAddress(t *testing.T) {
	counts := &takes{MemStore: ratelimit.NewMemStore(0)}
	c := testConfig(t, &script{})
	c.Counts, c.Salt = counts, []byte("salt")
	_, me := newPage(t, c)
	want(t, me.begin(), 200, "")
	want(t, me.say("Hello"), 200, "")
	all := strings.Join(counts.buckets, " ")
	if len(counts.buckets) != 3 || strings.Contains(all, me.address) || !strings.Contains(all, ratelimit.Hash(c.Salt, me.address)) || strings.Contains(all, me.secret) {
		t.Errorf("counted under %q", counts.buckets)
	}
}

func TestOff(t *testing.T) {
	c := testConfig(t, &script{})
	c.Off, c.Model, c.Ask, c.HumanCheck = true, nil, nil, nil
	p, me := newPage(t, c)
	if p.On() {
		t.Error("On")
	}
	want(t, me.begin(), 503, "chat_off")
	want(t, me.say("Hello"), 503, "chat_off")
	want(t, me.do("/api/ask/"+turnID(1)+"/stop", "", nil), 401, "no_session")
	if p, _ := newPage(t, testConfig(t, &script{})); !p.On() {
		t.Error("not On")
	}
}

// Two chats of one product with nothing but a shared amount: no count of any
// kind, and each chat's costs in its own memory.
func TestChatsWithOneBudgetAndNoCounts(t *testing.T) {
	budget, err := guardrail.NewBudget(1_000_000)
	if err != nil {
		t.Fatal(err)
	}
	config := func(name string) PageConfig {
		c := testConfig(t, &script{})
		c.Rules.Name, c.Rules.MessagesPerConversation, c.Rules.Spend.Day = name, 0, 0
		c.PerAddress, c.StartsPerAddress, c.Budget = 0, 0, budget
		return c
	}
	_, one := newPage(t, config("one"))
	_, two := newPage(t, config("two"))
	for range startsDay + 1 {
		want(t, one.begin(), 200, "")
	}
	for range perDay + 1 {
		want(t, one.say("What is it?"), 200, "")
	}
	want(t, two.begin(), 200, "")
	want(t, two.say("What is it?"), 200, "")
	day, err := budget.Today(context.Background())
	if err != nil || day.Spent != 22*26 { // 11 micro-USD for a topic check and 15 for an answer
		t.Errorf("today %+v, %v", day, err)
	}
	if err := budget.Set(day.Least); err != nil {
		t.Fatal(err)
	}
	for _, v := range []*visitor{one, two} {
		r := v.say("What is it?")
		want(t, r, 429, guardrail.CodeSpend)
		if !strings.Contains(r.text, "resetsAt") {
			t.Errorf("no time: %s", r.text)
		}
	}
	if err := budget.Set(1_000_000); err != nil {
		t.Fatal(err)
	}
	want(t, two.say("What is it?"), 200, "")
}

func TestThePageKeepsTheRulesOnABudgetAlone(t *testing.T) {
	rules := testRules(t)
	rules.MessagesPerConversation, rules.Spend.Day = 0, 0
	guardrailtest.Run(t, guardrailtest.Harness{Rules: rules, Chat: func(tb testing.TB, p guardrailtest.Parts) guardrailtest.Send {
		c := testConfig(tb, &script{})
		c.Rules, c.PerAddress = rules, 0
		c.Counts, c.Spent, c.Prices, c.Ask, c.Model = p.Counts, p.Meter.Store, p.Meter.Prices, p.Ask, p.Model
		c.Budget, _ = guardrail.NewBudget(1_000_000)
		_, me := newPage(tb, c)
		if r := me.begin(); r.status != 200 {
			tb.Fatal(r.text)
		}
		return func(text string) (int, string) {
			r := me.say(text)
			return r.status, r.text
		}
	}})
}

func TestNewRefusesUnsafeSettings(t *testing.T) {
	for name, change := range map[string]func(*PageConfig){
		"Visitors":                func(c *PageConfig) { c.Rules.Visitors, c.Rules.Spend.PersonDay = false, 1_000_000 },
		"Tools":                   func(c *PageConfig) { c.Rules.Tools, c.Rules.MaxToolCalls = []string{"status"}, 1 },
		"Topics":                  func(c *PageConfig) { c.Rules.Topics = nil },
		"Spend.Day":               func(c *PageConfig) { c.Rules.Spend.Day = 0 },
		"HumanCheck":              func(c *PageConfig) { c.HumanCheck = nil },
		"Action":                  func(c *PageConfig) { c.Action = "" },
		"Site":                    func(c *PageConfig) { c.Site = "" },
		"Cookie":                  func(c *PageConfig) { c.Cookie = "example_ask" },
		"StartsPerAddress":        func(c *PageConfig) { c.StartsPerAddress = -1 },
		"PerAddress":              func(c *PageConfig) { c.PerAddress = -1 },
		"Origin":                  func(c *PageConfig) { c.Origin = "" },
		"Header":                  func(c *PageConfig) { c.Header = "" },
		"System":                  func(c *PageConfig) { c.System = " " },
		"Failed":                  func(c *PageConfig) { c.Failed = "" },
		"Model":                   func(c *PageConfig) { c.Model = nil },
		"Ask":                     func(c *PageConfig) { c.Ask = nil },
		"MaxConversations":        func(c *PageConfig) { c.MaxConversations = -1 },
		"Life":                    func(c *PageConfig) { c.Life = 25 * time.Hour },
		"Counter":                 func(c *PageConfig) { c.Counts = struct{ ratelimit.Store }{ratelimit.NewMemStore(0)} },
		"MessagesPerConversation": func(c *PageConfig) { c.Rules.MessagesPerConversation = -1 },
	} {
		c := testConfig(t, &script{})
		change(&c)
		if _, err := NewPage(c); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := CallPrice(nil, "made-up", 1, 1); err == nil {
		t.Error("a model with no price has a budget")
	}
	for s, ok := range map[string]bool{
		site: true, "https://www.example.com:8443": true, "http://localhost:5173": true, "http://127.0.0.1": true,
		"http://www.example.com": false, "https://*.example.com": false, "https://www.example.com/": false, "https://www.example.com https://other.example": false,
		"https://a@www.example.com": false, "https://www.example.com;": false, "*": false, "'self'": false, "https://": false, "https://www.example.com?x": false,
	} {
		if isOrigin(s) != ok {
			t.Errorf("isOrigin(%q) is %v", s, !ok)
		}
	}
}

func TestFramed(t *testing.T) {
	p, _ := newPage(t, testConfig(t, &script{}))
	get := func(h http.Handler) http.Header {
		w := httptest.NewRecorder()
		w.Header().Set("X-Frame-Options", "DENY") // the server's own headers, set before
		h.ServeHTTP(w, httptest.NewRequest("GET", "/ask", nil))
		return w.Result().Header
	}
	policy := func(values ...string) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) {
			w.Header()["Content-Security-Policy"] = values
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		}
	}
	const frames = "frame-ancestors " + site
	for name, c := range map[string]struct {
		set  func(http.ResponseWriter)
		want []string
	}{
		"no policy":       {func(http.ResponseWriter) {}, []string{frames}},
		"its own frames":  {policy("base-uri 'self'; Frame-Ancestors 'none'; object-src 'none'"), []string{frames, "base-uri 'self'; object-src 'none'"}},
		"several":         {policy("default-src 'self', frame-ancestors *", "frame-ancestors https://other.example", "script-src 'self';"), []string{frames, "default-src 'self'", "script-src 'self'"}},
		"only its frames": {policy("frame-ancestors 'none'"), []string{frames}},
	} {
		for end, finish := range map[string]func(http.ResponseWriter){
			"status": func(w http.ResponseWriter) { w.WriteHeader(404) },
			"early":  func(w http.ResponseWriter) { w.WriteHeader(103); policy(c.want[1:]...)(w); w.WriteHeader(200) },
			"body":   func(w http.ResponseWriter) { _, _ = io.WriteString(w, "page") },
			"flush":  func(w http.ResponseWriter) { _ = http.NewResponseController(w).Flush() },
			"none":   func(http.ResponseWriter) {},
		} {
			h := get(p.Framed(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { c.set(w); finish(w) })))
			if got := h.Values("Content-Security-Policy"); !slices.Equal(got, c.want) || h.Get("X-Frame-Options") != "" {
				t.Errorf("%s, %s: %q, X-Frame-Options %q", name, end, got, h.Get("X-Frame-Options"))
			}
		}
	}
	// Nothing else changes.
	other := get(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
	}))
	if other.Get("X-Frame-Options") != "DENY" || other.Get("Content-Security-Policy") != "frame-ancestors 'none'" {
		t.Errorf("%v", other)
	}
}

func TestConversationsAreForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, _ := newPage(t, testConfig(t, &script{}))
		held := func() int {
			synctest.Wait()
			p.mu.Lock()
			defer p.mu.Unlock()
			return len(p.talks)
		}
		secret := p.open("", notice{})
		time.Sleep(DefaultLife - time.Second)
		talk := p.of(secret)
		if talk == nil {
			t.Fatal("gone too early")
		}
		time.Sleep(DefaultLife - time.Second)
		if held() != 1 || talk.over.Err() != nil {
			t.Fatal("a message did not keep the conversation")
		}
		time.Sleep(2 * time.Second)
		if held() != 0 || p.of(secret) != nil || talk.over.Err() == nil {
			t.Fatal("still held after its time")
		}

		first, second := p.open("", notice{}), ""
		for i := range DefaultMaxConversations - 1 {
			time.Sleep(time.Millisecond)
			if next := p.open("", notice{}); i == 0 {
				second = next
			}
		}
		p.of(first)
		quiet := p.talks[sha(second)].Conversation
		p.open("", notice{})
		if held() != DefaultMaxConversations || p.of(first) == nil || p.of(second) != nil || quiet.over.Err() == nil {
			t.Fatal("the quietest conversation should have made room")
		}
		time.Sleep(2 * DefaultLife)
		if held() != 0 {
			t.Fatal("timers left over")
		}
	})
}

// stuck is a page that takes nothing: a write waits for its deadline.
type stuck struct {
	http.ResponseWriter
	mu       sync.Mutex
	deadline time.Time
	moved    chan struct{}
}

func (s *stuck) SetWriteDeadline(at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deadline = at
	close(s.moved)
	s.moved = make(chan struct{})
	return nil
}

func (s *stuck) Write([]byte) (int, error) {
	for {
		s.mu.Lock()
		at, moved := s.deadline, s.moved
		s.mu.Unlock()
		select {
		case <-time.After(time.Until(at)):
			return 0, os.ErrDeadlineExceeded
		case <-moved:
		}
	}
}

func TestAStuckPageGivesItsPlaceBackWhenTheConversationEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		counts := &slowCounts{MemStore: ratelimit.NewMemStore(0)}
		c := testConfig(t, &script{}).Config
		c.Counts = counts
		chat, err := New(c)
		if err != nil {
			t.Fatal(err)
		}
		// Each message is counted for a second before its answer opens, so the
		// conversation ends before that, during it and after it.
		for _, after := range []time.Duration{0, time.Second / 2, 3 * time.Second} {
			talk := NewConversation()
			time.AfterFunc(after, talk.End)
			w := &stuck{ResponseWriter: httptest.NewRecorder(), moved: make(chan struct{}), deadline: time.Now().Add(time.Hour)}
			start := time.Now()
			(&visitor{address: "198.51.100.1", web: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { chat.Turn(w, r, talk, nil) })}).say("Hello")
			if took := time.Since(start); took > max(after, 2*time.Second)+hurry {
				t.Errorf("ended after %v, the turn kept its place for %v", after, took)
			}
		}
	})
}

// late is a response whose deadline for an ended conversation is slow to set,
// and which tells when it is used after its handler returned.
type late struct {
	http.ResponseWriter
	t        *testing.T
	returned atomic.Bool
}

func (l *late) Flush() { l.ResponseWriter.(http.Flusher).Flush() }

func (l *late) SetWriteDeadline(at time.Time) error {
	if !at.IsZero() && time.Until(at) <= hurry {
		time.Sleep(20 * time.Millisecond)
	}
	if l.returned.Load() {
		l.t.Error("the response was used after its handler returned")
		return nil
	}
	return http.NewResponseController(l.ResponseWriter).SetWriteDeadline(at)
}

func TestNothingUsesTheResponseAfterTheTurn(t *testing.T) {
	for _, http2 := range []bool{false, true} {
		t.Run(fmt.Sprintf("http2=%v", http2), func(t *testing.T) {
			chat, err := New(testConfig(t, &script{hold: make(chan struct{})}).Config)
			if err != nil {
				t.Fatal(err)
			}
			var talk atomic.Pointer[Conversation]
			web := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				l := &late{ResponseWriter: w, t: t}
				chat.Turn(l, r, talk.Load(), nil)
				l.returned.Store(true)
			}))
			web.EnableHTTP2 = http2
			web.StartTLS()
			defer web.Close()
			for range 5 {
				now := NewConversation()
				talk.Store(now)
				r, err := http.NewRequest("POST", web.URL, strings.NewReader(message(nextTurn(), "Hello", false)))
				if err != nil {
					t.Fatal(err)
				}
				r.Header.Set("Origin", origin)
				r.Header.Set("Sec-Fetch-Site", "same-origin")
				r.Header.Set(header, "1")
				answer, err := web.Client().Do(r) // returns when the answer has begun
				if err != nil {
					t.Fatal(err)
				}
				if answer.StatusCode != 200 || (answer.ProtoMajor == 2) != http2 {
					t.Fatal(answer.Status, answer.Proto)
				}
				now.End()
				if _, err := io.Copy(io.Discard, answer.Body); err != nil {
					t.Error(err)
				}
				answer.Body.Close()
				time.Sleep(30 * time.Millisecond) // for what is still running
			}
		})
	}
}

func TestTheSameTurnTwiceAtOnceLeavesStopWithTheFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, me := newPage(t, testConfig(t, &script{hold: make(chan struct{})}))
		want(t, me.begin(), 200, "")
		turn := nextTurn()
		first := make(chan reply, 1)
		one, two := *me, *me
		go func() { first <- one.do("/api/ask", message(turn, "Hello", false), nil) }()
		synctest.Wait()
		want(t, two.do("/api/ask", message(strings.ToUpper(turn), "Hello", false), nil), 409, "chat_busy")
		want(t, two.do("/api/ask/"+turn+"/stop", "", nil), 200, "")
		synctest.Wait()
		select {
		case <-first:
		default:
			t.Error("the first answer was not stopped")
			two.begin() // ends it
		}
		// The place is free again: the turn may be asked once more.
		want(t, two.do("/api/ask", message(turn, "", false), nil), 400, "message_empty")
	})
}

type slowCounts struct{ *ratelimit.MemStore }

func (s *slowCounts) Take(ctx context.Context, bucket string, at time.Time, limit int) (bool, error) {
	time.Sleep(time.Second)
	return s.MemStore.Take(ctx, bucket, at, limit)
}

func TestStopAndALongAnswer(t *testing.T) {
	s := &script{hold: make(chan struct{})}
	p, me := newPage(t, testConfig(t, s))
	want(t, me.begin(), 200, "")
	web := httptest.NewUnstartedServer(me.web)
	web.Config.WriteTimeout, web.Config.ReadTimeout = 300*time.Millisecond, 200*time.Millisecond
	web.Start()
	defer web.Close()
	send := func(body string) *http.Response {
		t.Helper()
		r, _ := http.NewRequest("POST", web.URL+"/api/ask", strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set(header, "1")
		r.AddCookie(&http.Cookie{Name: cookie, Value: me.secret})
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	read := func(res *http.Response) string {
		t.Helper()
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatalf("cut off: %v %s", err, raw)
		}
		return string(raw)
	}

	res := send(message(nextTurn(), "Hello", false))
	time.Sleep(600 * time.Millisecond) // past both timeouts of the server
	s.hold <- struct{}{}
	if text := read(res); !strings.Contains(text, "[DONE]") {
		t.Fatal(text)
	}

	turn := nextTurn()
	res = send(message(turn, "Hello", false))
	want(t, me.say("Hello"), 409, guardrail.CodeBusy)
	want(t, me.do("/api/ask/not-a-turn/stop", "", nil), 400, "bad_request")
	want(t, me.do("/api/ask/"+turnID(999)+"/stop", "", nil), 200, "") // never was
	want(t, me.do("/api/ask/"+turn+"/stop", "", nil), 200, "")
	if text := read(res); !strings.Contains(text, "stopped") {
		t.Fatalf("not stopped: %s", text)
	}

	// The end of the conversation stops its answer too.
	res = send(message(nextTurn(), "Hello", false))
	p.open(me.secret, notice{})
	if text := read(res); !strings.Contains(text, "stopped") {
		t.Fatalf("still running: %s", text)
	}
}

// deadlines writes down the write deadlines that a handler sets.
type deadlines struct {
	http.ResponseWriter
	last time.Time
}

func (d *deadlines) SetWriteDeadline(at time.Time) error { d.last = at; return nil }

func TestAServerWithoutAWriteTimeoutKeepsNoDeadline(t *testing.T) {
	_, me := newPage(t, testConfig(t, &script{}))
	want(t, me.begin(), 200, "")
	for timeout, kept := range map[time.Duration]bool{0: false, time.Second: true} {
		w := &deadlines{ResponseWriter: httptest.NewRecorder()}
		web := me.web
		v := *me
		v.web = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			web.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), http.ServerContextKey, &http.Server{WriteTimeout: timeout})))
		})
		v.say("Hello")
		if w.last.IsZero() == kept {
			t.Errorf("with a timeout of %v the deadline left is %v", timeout, w.last)
		}
	}
}

func TestChatRefusesAGet(t *testing.T) {
	chat, err := New(testConfig(t, &script{}).Config)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []http.HandlerFunc{
		func(w http.ResponseWriter, r *http.Request) { chat.Turn(w, r, NewConversation(), nil) },
		func(w http.ResponseWriter, r *http.Request) { chat.Stop(w, r, NewConversation()) },
	} {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("GET", "/api/chat", nil))
		if w.Code != 405 {
			t.Errorf("status %d", w.Code)
		}
	}
}

func sha(secret string) key { return sha256.Sum256([]byte(secret)) }
