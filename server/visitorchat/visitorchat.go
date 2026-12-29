// Package visitorchat runs an agent chat for people who are not signed in, such
// as the questions chat on a product's website. Package guardrail keeps the
// rules of each message; this package is the server around it.
//
// It has two layers. A Chat takes the messages of a Conversation that the
// product keeps itself, with tools if the rules list any. A Page is a Chat that
// keeps its own conversations behind a cookie: it has the routes that start one,
// answer a message and stop an answer, and the headers with which one website
// may show the page in a frame. A Page has no tools.
//
// The product supplies its topics, limits, facts, model and keys. New and
// NewPage refuse settings that would leave the chat open to anybody.
//
// # One server
//
// Conversations are in this process's memory, and so are the day's budget and
// the counts unless Config.Spent and Config.Counts say otherwise. This fits a
// product that runs one copy of its server. With several copies a visitor's next
// message may reach one that does not know them, and each copy has a budget of
// its own; on functions that start and stop, a conversation ends with its
// function. Do not use the package there. A restart ends every conversation and
// starts the day's budget again, so give the model's key a limit at the provider
// as well.
//
// # Keeping conversations
//
// Nothing is kept unless the product gives a Keeper (Config.Keep) and switches it
// on. It then hands the product each ended conversation, without private details,
// unless the visitor said no.
package visitorchat

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/clientip"
	"github.com/more-than-code/product-kit/server/guardrail"
	"github.com/more-than-code/product-kit/server/httpx"
	"github.com/more-than-code/product-kit/server/ratelimit"
	"github.com/more-than-code/product-kit/server/turns"
	"github.com/more-than-code/product-kit/server/uistream"
	"github.com/more-than-code/product-kit/server/usage"
	"github.com/more-than-code/product-kit/server/usage/price"
	"github.com/more-than-code/product-kit/server/writecheck"
)

const (
	// deadline is how long one answer may take.
	deadline = 2 * time.Minute
	// hurry is how long the last words of an answer may take once its
	// conversation is over, so that a slow page gives its place back.
	hurry = 5 * time.Second
)

// CodeNetwork refuses a message from an address that has sent Config.PerAddress
// today: people on one network share an address, so it can be the visitor's first.
// The web package's chat entry has words for it.
const CodeNetwork = "chat_network_limit"

// Config is one chat. A product with two chats makes two, each with rules of its
// own name: they then share no counts, and a budget only through Budget.
type Config struct {
	// Off makes a chat that answers chat_off, for a product whose model key is
	// not set. Model, Ask and PageConfig.HumanCheck may then be missing; every
	// other setting is checked all the same.
	Off bool

	// Rules are the guardrail's. Visitors must be set. CallPrice gives
	// Spend.PerCall.
	Rules guardrail.Rules
	// System is the product's prompt with its facts, the same for every visitor
	// so that the provider's prompt cache holds. A visitor can get a model to
	// repeat it: put nothing secret in it.
	System string
	// Failed is the line a visitor reads when the model did not answer, such as
	// "The chat can't answer right now. You can write to support@example.com."
	Failed string

	// Model makes the model of one turn (guardrail.Turn.Model), and Ask the
	// topic check's call (guardrail.Config.Ask). Give the chat a key of its own,
	// with a limit at the provider.
	Model func(context.Context, guardrail.Prepared) (agent.Model, error)
	Ask   func(context.Context, guardrail.Question) (guardrail.Answer, error)
	// ErrorStatus reads the provider's HTTP status from a failed call's error, or
	// 0 when it has none, for the log. The error's own text is never logged: it
	// can hold what the visitor wrote. Optional.
	ErrorStatus func(error) int

	// Origin is where the chat's own page is served, such as
	// "https://app.example.com", and Header the header its script sets to "1"
	// (the web package's withCsrf). A POST without both is refused.
	Origin string
	Header string
	// Client works out the visitor's address, which PerAddress counts.
	Client clientip.Resolver
	// PerAddress is how many messages one address may send in a UTC day, over
	// all its conversations. Optional: 0 is no count, and one visitor can then
	// use up the day's budget alone.
	PerAddress int

	// Budget is a day's amount that this chat shares with the product's others,
	// and that can change while the server runs. Rules.Spend.Day is then
	// optional.
	Budget *guardrail.Budget

	// Counts holds the message counts. Nil keeps them in memory. For a Page it
	// must be a ratelimit.Counter too.
	Counts ratelimit.Store
	// Salt has addresses counted under a ratelimit.Hash. Set it when Counts is a
	// database.
	Salt []byte
	// Spent stores what each model call cost, which the day's budget reads. Nil
	// keeps it in memory.
	Spent usage.Store
	// Prices prices the calls. Nil uses Anthropic's list prices (price.Claude).
	Prices *price.Table

	// Keep is handed each ended conversation, for a product that keeps them for a
	// while to learn what visitors ask. Nil, and a Keeper that is switched off,
	// keep nothing.
	Keep *Keeper

	// Log is told of failures, never of a message, a cookie or a key. Nil uses
	// slog.Default.
	Log *slog.Logger
}

// Chat answers the messages of visitors. Safe for concurrent use.
type Chat struct {
	cfg     Config
	guard   *guardrail.Guard // nil when Off
	turns   *turns.Registry
	limits  *ratelimit.Limiter
	message ratelimit.Rule
	write   writecheck.Policy
	keep    int // earlier messages that a turn can read
}

// New checks the settings and returns their Chat. Make it when the server
// starts, and do not start on an error.
func New(c Config) (*Chat, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	if c.Log == nil {
		c.Log = slog.Default()
	}
	if c.Counts == nil {
		c.Counts = ratelimit.NewMemStore(0)
	}
	if c.Spent == nil {
		c.Spent = &spent{}
	}
	if c.Prices == nil {
		var err error
		if c.Prices, err = price.New(price.Claude()); err != nil {
			return nil, err
		}
	}
	ask := c.Ask
	if c.Off {
		ask = func(context.Context, guardrail.Question) (guardrail.Answer, error) {
			return guardrail.Answer{}, errors.New("the chat is off")
		}
	}
	guard, err := guardrail.New(guardrail.Config{
		Rules: c.Rules, Counts: c.Counts, Budget: c.Budget, Ask: ask, Log: c.Log,
		Meter: &usage.Meter{Store: c.Spent, Prices: c.Prices, Log: c.Log},
	})
	if err != nil {
		return nil, err
	}
	limits, err := ratelimit.New(c.Counts, nil)
	if err != nil {
		return nil, err
	}
	keep := c.Rules.MaxHistory
	if keep == 0 {
		keep = guardrail.DefaultMaxHistory
	}
	return &Chat{
		cfg: c, guard: guard, limits: limits, keep: keep,
		turns:   &turns.Registry{Store: hereOnly{}},
		message: ratelimit.Rule{Kind: "chat-" + c.Rules.Name + "-address", Window: 24 * time.Hour, Limit: c.PerAddress},
		write:   writecheck.Policy{Header: c.Header, Origins: []string{c.Origin}, SameOriginOnly: true},
	}, nil
}

func (c Config) check() error {
	var missing []string
	need := func(ok bool, what string) {
		if !ok {
			missing = append(missing, what)
		}
	}
	need(c.Rules.Visitors, "Rules.Visitors (this package is for people who are not signed in)")
	need(strings.TrimSpace(c.System) != "", "System")
	need(strings.TrimSpace(c.Failed) != "", "Failed")
	need(c.Off || c.Model != nil, "Model (or Off)")
	need(c.Off || c.Ask != nil, "Ask (or Off)")
	need(isOrigin(c.Origin), `Origin ("https://app.example.com", with no path)`)
	need(headerShape.MatchString(c.Header), "Header")
	need(c.PerAddress >= 0, "PerAddress of 0 or more")
	return refusal(c.Rules.Name, missing)
}

func refusal(name string, missing []string) error {
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("visitorchat: the chat %q needs: %s", name, strings.Join(missing, "; "))
}

var (
	headerShape = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
	hostShape   = regexp.MustCompile(`^[a-z0-9.-]+(:[0-9]+)?$`)
)

// isOrigin takes what a browser sends as an Origin: https, or http to this
// machine, and nothing after the host. It goes into a policy header, so a
// wildcard or a second value must not pass.
func isOrigin(s string) bool {
	u, err := url.Parse(s)
	if err != nil || !hostShape.MatchString(u.Host) || s != u.Scheme+"://"+u.Host {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")
}

// CallPrice is what the dearest single model call can cost, in micro-USD, for
// guardrail.Spend.PerCall: input is more than the longest input in tokens (the
// prompt with its facts, the history, the message and the tool results), and
// reply is Rules.MaxReplyTokens. Nil prices are Anthropic's list prices. A model
// without a price of its own is an error: its budget could not be kept.
func CallPrice(prices *price.Table, model string, input, reply int64) (int64, error) {
	if prices == nil {
		var err error
		if prices, err = price.New(price.Claude()); err != nil {
			return 0, err
		}
	}
	cost, known := prices.Cost(model, price.Counts{CacheWrite5m: input, Output: reply}, time.Now())
	if !known {
		return 0, fmt.Errorf("visitorchat: the model %q has no known price", model)
	}
	return cost, nil
}

// On says whether the chat answers, for the page to know before it shows one.
func (c *Chat) On() bool { return !c.cfg.Off }

// Conversation is one visitor's, in memory only. The product keeps it with
// whatever stands for the visitor, and ends it with that; a Page keeps its own.
type Conversation struct {
	id      string // stands for the visitor in the counts, so no secret is needed there
	started time.Time
	over    context.Context
	end     context.CancelFunc

	mu       sync.Mutex
	messages []said
	running  map[string]*asked // by turn id
	asking   *asked            // the first of them; the guardrail turns the others away
	kept     record
}

type said struct {
	turn string
	guardrail.Message
	end string // of an answer that is not whole, in the web package's words
}

// asked is a question whose answer is still being written.
type asked struct {
	Turn  string `json:"turn_id"`
	Text  string `json:"text"`
	retry bool
}

// NewConversation starts an empty one. Call End when the visitor is gone.
func NewConversation() *Conversation {
	over, end := context.WithCancel(context.Background())
	return &Conversation{id: rand.Text(), started: time.Now(), over: over, end: end, running: map[string]*asked{}}
}

// End stops the answer that is running, if any, and then hands the conversation
// to Config.Keep. A message sent later is stopped before it is answered.
func (t *Conversation) End() {
	t.end()
	t.leave()
}

// claim refuses a turn that is running already, whose place in the registry a
// second one would take, so that Stop no longer found the first.
func (t *Conversation) claim(question asked) (release func(), ok bool) {
	turn := strings.ToLower(question.Turn) // as the registry has it
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.running[turn] != nil {
		return nil, false
	}
	t.running[turn] = &question
	if t.asking == nil {
		t.asking = &question
	}
	return func() {
		t.mu.Lock()
		delete(t.running, turn)
		if t.asking == &question {
			t.asking = nil
			for _, next := range t.running { // came while this one was on its way out
				t.asking = next
			}
		}
		t.mu.Unlock()
		t.leave()
	}, true
}

// before is the conversation up to this question. A question that is asked
// again takes the place of the last one.
func (t *Conversation) before(turn, text string, retry bool) []guardrail.Message {
	t.mu.Lock()
	defer t.mu.Unlock()
	earlier := t.earlier(turn, text, retry)
	out := make([]guardrail.Message, len(earlier))
	for i, m := range earlier {
		out[i] = m.Message
	}
	return out
}

// earlier needs t.mu.
func (t *Conversation) earlier(turn, text string, retry bool) []said {
	if n := len(t.messages); n >= 2 {
		if last := t.messages[n-2]; last.turn == turn || retry && last.Text == text {
			return t.messages[:n-2]
		}
	}
	return t.messages
}

// keep adds a question and its answer, in place of the last ones when it was
// asked again, and forgets what no turn reads any more.
func (t *Conversation) keep(turn, question, answer, end string, retry bool, most int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.messages = append(t.earlier(turn, question, retry),
		said{turn, guardrail.Message{Role: guardrail.RoleUser, Text: question}, ""},
		said{turn, guardrail.Message{Role: guardrail.RoleAssistant, Text: answer}, end})
	if more := len(t.messages) - most; more > 0 {
		t.messages = append([]said(nil), t.messages[more:]...)
	}
}

// Turn answers POST {"turn_id", "text", "retry", "keep", "language"}: it takes
// one message of t and streams the answer, which goes on when the page closes. t is nil when the
// request belongs to no conversation. tools are the turn's own; the rules must
// list them, and each must do no harm whoever steers it.
//
// retry says that the question is asked again: it takes the place of the last
// one. A question off the topics is not kept, so the model never reads it later.
//
// keep and language are for Config.Keep, and the web package sends them: true
// when the page shows the notice about keeping, false when the visitor said no.
// One message without true ends the keeping of all of t.
func (c *Chat) Turn(w http.ResponseWriter, r *http.Request, t *Conversation, tools []agent.Tool) {
	if c.allowed(w, r) {
		c.turn(w, r, func() *Conversation { return t }, tools)
	}
}

func (c *Chat) turn(w http.ResponseWriter, r *http.Request, conversation func() *Conversation, tools []agent.Tool) {
	var body struct {
		Turn  string `json:"turn_id"`
		Text  string `json:"text"`
		Retry bool   `json:"retry"`
		notice
	}
	// A character is 12 bytes at most in JSON; beside the text there is an id.
	if !readBody(w, r, 1<<10+12*int64(c.cfg.Rules.MaxMessageChars), &body) {
		return
	}
	if !turns.IsTurnID(body.Turn) {
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", nil)
		return
	}
	if c.cfg.Off {
		httpx.WriteError(w, http.StatusServiceUnavailable, "chat_off", nil)
		return
	}
	t := conversation()
	if t == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "no_session", nil)
		return
	}
	t.heed(c, body.notice)
	if c.message.Limit > 0 {
		ok, wait, err := c.limits.Allow(r.Context(), c.message, c.address(r))
		if err != nil {
			c.uncounted(w, err)
			return
		}
		if !ok {
			now := time.Now()
			(&guardrail.Refused{Code: CodeNetwork, ResetsAt: now.Add(wait)}).Write(w, now)
			return
		}
	}

	text := body.Text
	if body.Retry {
		text = c.guard.Clean(text) // the form in which the first one was kept
	}
	release, ok := t.claim(asked{Turn: body.Turn, Text: text, retry: body.Retry})
	if !ok {
		(&guardrail.Refused{Code: guardrail.CodeBusy}).Write(w, time.Now())
		return
	}
	defer release()
	history := t.before(body.Turn, text, body.Retry)
	defer restoreDeadline(w, r)
	parent, end := context.WithCancelCause(context.WithoutCancel(r.Context()))
	defer end(nil)
	hurried := make(chan struct{})
	stop := context.AfterFunc(t.over, func() {
		defer close(hurried)
		end(turns.ErrStopped)
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(hurry))
	})
	defer func() {
		if !stop() { // it has started, and w must not be used after this returns
			<-hurried
		}
	}()
	ctx, done := c.turns.Start(parent, t.id, body.Turn)
	defer done()
	var stream *uistream.Writer
	out, err := c.guard.Run(ctx, guardrail.Turn{
		Person: t.id, Conversation: t.id, Started: t.started,
		Text: body.Text, History: history, System: c.cfg.System, Tools: tools, Model: c.cfg.Model,
		Open: func() *uistream.Writer {
			// An answer takes longer than a server's usual write timeout.
			if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(deadline + 30*time.Second)); err != nil {
				c.cfg.Log.Warn("a long answer may be cut off", "chat", c.cfg.Rules.Name, "err", err)
			}
			if t.over.Err() != nil { // ended just now: the line above must not give it more time
				_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(hurry))
			}
			stream = uistream.New(w)
			return stream
		},
		Options: agent.Options{
			Deadline: deadline, MessageID: body.Turn, ErrorText: c.cfg.Failed,
			OnToolPanic: func(tool string, _ any, _ []byte) {
				c.cfg.Log.Error("panic in a chat tool", "chat", c.cfg.Rules.Name, "tool", tool)
			},
		},
		CallSite: c.cfg.Rules.Name, Action: "chat_turn", RunKey: body.Turn,
	})
	var limit *guardrail.Refused
	switch {
	case errors.As(err, &limit):
		limit.Write(w, time.Now())
		return
	case err != nil:
		c.cfg.Log.Error("a chat turn could not start", "chat", c.cfg.Rules.Name, "why", c.why(err))
		httpx.WriteError(w, http.StatusServiceUnavailable, "chat_failed", nil)
		return
	case out.Err != nil:
		c.cfg.Log.Error("a chat answer failed", "chat", c.cfg.Rules.Name, "why", c.why(out.Err))
	}
	left, kept := ending(out)
	if out.End != guardrail.EndRefused { // the model never reads a question off its topics
		t.keep(body.Turn, out.Text, stream.Text(), left, body.Retry, c.keep)
	}
	t.recordTurn(body.Turn, KeptTurn{Question: out.Text, Answer: stream.Text(), End: kept}, body.Retry)
}

// ending is how an answer ended, in the web package's words ("" for a whole
// one) and in a Keeper's.
func ending(out guardrail.Outcome) (page, kept string) {
	switch out.End {
	case guardrail.EndRefused:
		return out.End, KeptRefused
	case agent.EndStopped:
		return out.End, KeptStopped
	case agent.EndDeadline, agent.EndError:
		return out.End, KeptFailed
	}
	if out.Finish == uistream.FinishLength {
		return uistream.FinishLength, KeptAnswered
	}
	return "", KeptAnswered
}

// restoreDeadline takes back a turn's write deadline. A server with a
// WriteTimeout sets a new one for each request; one without would let the old
// one cut off a later request on the same connection.
func restoreDeadline(w http.ResponseWriter, r *http.Request) {
	if s, ok := r.Context().Value(http.ServerContextKey).(*http.Server); ok && s.WriteTimeout > 0 {
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
}

// Stop answers POST …/{turn}/stop: it stops the running answer of t that the
// path value "turn" names. It answers the same for one that has ended or never
// was.
func (c *Chat) Stop(w http.ResponseWriter, r *http.Request, t *Conversation) {
	if c.allowed(w, r) {
		c.stop(w, r, t)
	}
}

func (c *Chat) stop(w http.ResponseWriter, r *http.Request, t *Conversation) {
	if t == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "no_session", nil)
		return
	}
	if _, err := c.turns.Stop(r.Context(), t.id, r.PathValue("turn")); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, struct{}{})
}

// allowed lets only the chat's own page post. A GET is refused too, so that a
// route without its method in the pattern does not open a way around the check.
func (c *Chat) allowed(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return false
	}
	if !c.write.Allowed(r) {
		httpx.WriteError(w, http.StatusForbidden, "forbidden", nil)
		return false
	}
	return true
}

// address is what the limits count a visitor's address under. Visitors whose
// address cannot be told share one count.
func (c *Chat) address(r *http.Request) string {
	key := clientip.Key(c.cfg.Client.Addr(r))
	if key != "" && len(c.cfg.Salt) > 0 {
		return ratelimit.Hash(c.cfg.Salt, key)
	}
	return key
}

// uncounted refuses a request whose limit could not be read: a store that is
// down must not open the chat. A store's error can hold an address, so only its
// type is logged.
func (c *Chat) uncounted(w http.ResponseWriter, err error) {
	c.cfg.Log.Error("a chat's limit could not be read", "chat", c.cfg.Rules.Name, "type", fmt.Sprintf("%T", err))
	httpx.WriteError(w, http.StatusServiceUnavailable, "unavailable", nil)
}

// why is what may be logged of a failed model call: never its text.
func (c *Chat) why(err error) any {
	if c.cfg.ErrorStatus != nil {
		if status := c.cfg.ErrorStatus(err); status != 0 {
			return status
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "deadline"
	}
	return "other"
}

// readBody reads the one small JSON object a route takes, and refuses any field
// it does not know, such as a history.
func readBody(w http.ResponseWriter, r *http.Request, most int64, into any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, most))
	dec.DisallowUnknownFields()
	if dec.Decode(into) != nil || dec.Decode(&struct{}{}) != io.EOF {
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", nil)
		return false
	}
	return true
}

// hereOnly keeps no stops: a conversation is in one process, where the registry
// stops a running turn at once, and a stop for any other turn leaves nothing
// behind.
type hereOnly struct{}

func (hereOnly) RecordStop(context.Context, string, string) error { return nil }

func (hereOnly) Stopped(context.Context, string, string) (bool, error) { return false, nil }
