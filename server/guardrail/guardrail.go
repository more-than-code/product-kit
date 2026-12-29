// Package guardrail runs one turn of an in-app agent chat through a fixed
// list of checks. The kit owns the checks and their order; a product fills in
// its Rules, and calls Guard.Run in place of agent.Run.
//
// For every message, in this order:
//
//  1. The message's length, one reply at a time for each person, and the
//     replies running at once.
//  2. The spend caps, then the person's messages (a day, a conversation), so
//     that a message refused at a cap is not counted. Nothing up to here
//     calls a model.
//  3. Secrets in known shapes are taken out of the message and the history.
//  4. The product's own blocked phrases, if any, and the topic check: a small
//     model call of its own, always for a chat with visitors. On "no" the turn
//     ends with the product's refusal line, and no tool has run.
//  5. The reply: only the listed tools, at most Rules.MaxToolCalls of them,
//     the spend caps again before each model call.
//  6. Each tool result reaches the model with its secrets taken out, cut to
//     size, and marked as data.
//  7. Each model call's cost is recorded as it ends.
//
// A turn with a FollowUp, in which the agent tells what became of an action the
// person decided on, takes the same way, with a note the kit writes in place
// of the message.
//
// What it cannot do: make a model obey. The topic check and the prompt are
// models, so a person who tries hard enough sometimes gets an answer off the
// subject, and an instruction hidden in a tool result is sometimes followed.
// Two things hold whatever the model does, and a chat's safety rests on them:
// a tool the product lists must do no harm whoever steers it, and the reply
// must be shown without pictures or outside links (the web package's chat
// entry does that). Nothing secret belongs in a prompt.
//
// It also does not cover a tool the provider runs itself, such as Claude's web
// search: it is not on the list and its results are not marked. Leave it off.
package guardrail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/ratelimit"
	"github.com/more-than-code/product-kit/server/uistream"
	"github.com/more-than-code/product-kit/server/usage"
)

// Rules are what a product supplies. New refuses rules that leave a chat
// open: every field without "optional" is required. Guard.SetLimits changes the
// ones in Limits while the server runs.
type Rules struct {
	// Name names the chat in the counts and in the usage rows' Plan, such as
	// "support" or "demo": lower-case letters, digits, "-" and "_". Two chats
	// of one product have two names, and two budgets unless they share a
	// Config.Budget. It must not be the name
	// of a plan the product sells, whose rows would count in Spend.Day.
	Name string
	// Visitors is set for a chat with people who are not signed in. The topic
	// check then always runs, and all of them share one usage account
	// (VisitorAccount), so Spend.PersonDay is not used.
	Visitors bool

	// Topics are what the chat helps with, in plain words, each a phrase that
	// can follow "helps with": "deploying services with Example". A person asks
	// on the product's own page and leaves its name out, and both models are
	// told so: a topic need not say it.
	Topics []string
	// Refusal is the one line a person gets for anything else.
	Refusal string
	// Refusals are the same line in other languages, by language tag as
	// <html lang> has it: {"zh-Hans": "…", "zh-Hant": "…"}. Optional. A person
	// gets the one in the language of their message, and Refusal when there is
	// none or when a message matched Blocked, which asks no model.
	Refusals map[string]string
	// CheckTopics turns the topic check on for signed-in people too.
	// Optional: without it their chat keeps to its topics by the prompt only.
	CheckTopics bool
	// Blocked are patterns that end a turn with the refusal line. Optional,
	// and off by default: a list of phrases refuses honest questions and is
	// easy to get around.
	Blocked []*regexp.Regexp

	// Tools are the names of the tools the chat may use. Optional: without
	// any, no tool is offered.
	Tools []string
	// MaxToolCalls is the tool calls of one reply. Required with Tools. The
	// model is called at most once more than this.
	MaxToolCalls int
	// MaxToolChars is how much of one tool result the model gets, in
	// characters. Optional: DefaultMaxToolChars.
	MaxToolChars int

	// MaxMessageChars is the longest message, in characters (runes).
	MaxMessageChars int
	// MessagesPerDay and MessagesPerConversation are the messages one person
	// may send in a UTC day, and in one conversation. Optional: 0 is no count,
	// and Spend alone limits the chat.
	MessagesPerDay          int
	MessagesPerConversation int
	// MaxReplyTokens is the longest answer of one model call, in tokens. It
	// reaches the product's model as Prepared.MaxTokens; the product must
	// pass it on.
	MaxReplyTokens int64
	// MaxHistory is how many earlier messages go to the model. Optional:
	// DefaultMaxHistory.
	MaxHistory int
	// MaxHistoryChars is how much of them goes, in characters, over all, and
	// a short note for each message that is cut comes on top. The
	// newest are kept, and what is left starts with one of the person's.
	// Optional: MaxHistory times MaxMessageChars, and at least room for two
	// questions with the longest replies. The topic check reads the same
	// history as the model.
	MaxHistoryChars int
	// MaxRunning is how many replies run at once, over all people, in this
	// process.
	MaxRunning int

	Spend Spend
	// Secrets are the product's own secret shapes, beside the kit's.
	// Optional. A match is replaced whole.
	Secrets []*regexp.Regexp
}

// Spend are the caps on what the model calls cost, in micro-USD.
type Spend struct {
	// Day is what the whole chat may spend in a UTC day. Optional with a
	// Config.Budget, of which it is then the most that this chat may use.
	Day int64
	// KeepForTrusted is the part of Day that only a Turn with Trusted may
	// use, so that new accounts cannot end the day for everyone. Optional, and
	// only with Day.
	KeepForTrusted int64
	// PersonDay is what one person may spend in a UTC day, over all the usage
	// rows of their account. Required unless Rules.Visitors.
	PersonDay int64
	// Person30Days is what one person may spend in any 30 days. Optional.
	Person30Days int64
	// PerCall is what the dearest single model call can cost: its longest
	// input (the prompt, MaxHistoryChars, MaxMessageChars or a FollowUp's note
	// of at most 3,200 characters, and MaxToolChars for each tool call) and MaxReplyTokens of output. A call starts only
	// when that much is left, counting the calls already running in this
	// process. Set it too
	// low and a cap can be passed by the difference. With more than one
	// process, each can start calls the others do not see yet, so a cap can be
	// passed by up to MaxRunning calls for each further process.
	PerCall int64
}

// Defaults for Rules.
const (
	DefaultMaxToolChars = 8_000
	DefaultMaxHistory   = 20
)

// replyCharsPerToken is how many characters a reply's token is at most, on
// average.
const replyCharsPerToken = 4

func (r Rules) maxReplyChars() int { return int(r.MaxReplyTokens) * replyCharsPerToken }

// VisitorAccount is the usage account that all visitors share.
const VisitorAccount = "visitor"

// EndRefused is Outcome.End when the turn ended with the refusal line. The
// other values are package agent's.
const EndRefused = "refused"

// Config is what New needs.
type Config struct {
	Rules Rules
	// Counts holds the message counts: a ratelimit.MemStore where one process
	// serves, the product's database otherwise.
	Counts ratelimit.Store
	// Meter prices and stores each model call, and answers what was spent.
	// Its Store and Prices are required.
	Meter *usage.Meter
	// Budget is a day's amount that this chat shares with others. Optional
	// when Spend.Day is set.
	Budget *Budget
	// Ask makes the topic check's model call. Required when Rules.Visitors or
	// Rules.CheckTopics.
	Ask func(ctx context.Context, q Question) (Answer, error)
	// Log is told of a mistake in the wiring, never of what a person wrote.
	// nil uses slog.Default.
	Log *slog.Logger
	// Now is the clock; nil uses time.Now. Give the Meter the same one.
	Now func() time.Time
}

// Guard runs chat turns under one set of rules. Safe for concurrent use.
type Guard struct {
	rules   Rules // what is in Limits is read from limits
	limits  atomic.Pointer[Limits]
	counts  ratelimit.Store
	ask     func(context.Context, Question) (Answer, error)
	log     *slog.Logger
	now     func() time.Time
	spend   *ledger
	running *running
	secrets *redactor
	prune   *pruner
}

var (
	nameShape = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)
	toolShape = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	langShape = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
)

func (r Rules) check(shared bool) error {
	var missing []string
	need := func(ok bool, what string) {
		if !ok {
			missing = append(missing, what)
		}
	}
	blank := func(s string) bool { return strings.TrimSpace(s) == "" }
	need(nameShape.MatchString(r.Name), "Name (a-z, 0-9, - and _)")
	need(len(r.Topics) > 0 && !slices.ContainsFunc(r.Topics, blank), "Topics")
	need(!blank(r.Refusal), "Refusal")
	for _, lang := range r.languages() {
		need(langShape.MatchString(lang) && !blank(r.Refusals[lang]), fmt.Sprintf("a language tag and a line for Refusals %q", lang))
	}
	need(r.MaxMessageChars > 0, "MaxMessageChars")
	need(r.MessagesPerDay >= 0 && r.MessagesPerConversation >= 0, "MessagesPerDay and MessagesPerConversation of 0 or more")
	need(r.MaxReplyTokens > 0, "MaxReplyTokens")
	need(r.MaxRunning > 0, "MaxRunning")
	need(r.MaxToolChars >= 0 && r.MaxHistory >= 0 && r.MaxHistoryChars >= 0, "MaxToolChars, MaxHistory and MaxHistoryChars of 0 or more")
	need(r.MaxToolCalls >= 0 && (len(r.Tools) == 0) == (r.MaxToolCalls == 0), "Tools and MaxToolCalls together")
	for i, t := range r.Tools {
		need(toolShape.MatchString(t) && !slices.Contains(r.Tools[:i], t), fmt.Sprintf("a plain name, once, for tool %q", t))
	}
	need(!slices.Contains(r.Blocked, nil) && !slices.Contains(r.Secrets, nil), "patterns that are not nil")
	s := r.Spend
	need(s.PerCall > 0, "Spend.PerCall")
	need(shared && s.Day == 0 && s.KeepForTrusted == 0 || s.Day > 0 && s.KeepForTrusted >= 0 && s.Day-s.KeepForTrusted >= s.PerCall, "Spend.Day of at least one call beside KeepForTrusted")
	need(r.Visitors || (s.PersonDay >= s.PerCall && s.PersonDay > 0), "Spend.PersonDay of at least one call")
	need(s.Person30Days >= 0 && (s.Person30Days == 0 || s.Person30Days >= s.PerCall), "Spend.Person30Days of at least one call")
	if len(missing) > 0 {
		return fmt.Errorf("guardrail: the rules of chat %q need: %s", r.Name, strings.Join(missing, "; "))
	}
	return nil
}

// languages are the tags of Refusals, in a fixed order.
func (r Rules) languages() []string { return slices.Sorted(maps.Keys(r.Refusals)) }

// New checks the rules and returns their Guard. Make it when the server
// starts, one for each chat, and do not start on an error: a chat whose rules
// are incomplete must not open.
func New(c Config) (*Guard, error) {
	if err := c.Rules.check(c.Budget != nil); err != nil {
		return nil, err
	}
	if c.Counts == nil || c.Meter == nil || c.Meter.Store == nil || c.Meter.Prices == nil {
		return nil, errors.New("guardrail: Counts and a Meter with a Store and Prices are required")
	}
	r := c.Rules
	r.CheckTopics = r.CheckTopics || r.Visitors
	if r.CheckTopics && c.Ask == nil {
		return nil, errors.New("guardrail: Ask is required for the topic check (always on for visitors)")
	}
	if r.MaxToolChars == 0 {
		r.MaxToolChars = DefaultMaxToolChars
	}
	if r.MaxHistory == 0 {
		r.MaxHistory = DefaultMaxHistory
	}
	if r.MaxHistoryChars == 0 {
		r.MaxHistoryChars = max(r.MaxHistory*r.MaxMessageChars, 2*(r.MaxMessageChars+r.maxReplyChars()))
	}
	// The caller's slices stay the caller's: a later change must not reach a running chat.
	r.Topics, r.Tools = slices.Clone(r.Topics), slices.Clone(r.Tools)
	r.Refusals = maps.Clone(r.Refusals)
	r.Blocked, r.Secrets = slices.Clone(r.Blocked), slices.Clone(r.Secrets)
	g := &Guard{rules: r, counts: c.Counts, ask: c.Ask, log: c.Log, now: c.Now}
	if g.log == nil {
		g.log = slog.Default()
	}
	if g.now == nil {
		g.now = time.Now
	}
	limits := r.limits()
	g.limits.Store(&limits)
	g.spend = newLedger(c.Meter, r, g.now, g.log)
	if c.Budget != nil {
		g.spend.shared = c.Budget
		if err := c.Budget.join(g.spend); err != nil {
			return nil, err
		}
	}
	g.running = &running{people: map[string]bool{}}
	g.secrets = &redactor{own: r.Secrets}
	g.prune = &pruner{}
	return g, nil
}

// Message is one earlier message of the conversation.
type Message struct {
	// Role is RoleUser, RoleAssistant or RoleNote.
	Role string
	Text string
}

// Roles of a Message.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	// RoleNote is for a note that Guard.Note made (Outcome.Text of a turn with
	// a FollowUp). Only from the server's own store, never from a request: it
	// goes to the model as it stands, neither cleaned again nor cut to
	// Rules.MaxMessageChars. What is not such a note is left out. In Prepared
	// it has RoleUser, which is how a model takes it.
	RoleNote = "note"
)

// Turn is one message a person sent.
type Turn struct {
	// Person is who sent it: the account's id, or the visitor's session. It
	// comes from the product's session, never from the request's body.
	Person string
	// Conversation and Started are the conversation's id and when it began,
	// for Rules.MessagesPerConversation. They come from the server too. A
	// conversation takes messages for 24 hours.
	Conversation string
	Started      time.Time
	// Trusted lets the turn use Spend.KeepForTrusted.
	Trusted bool
	// Text is the message, and History the ones before it, oldest first. Take
	// History from the server's own store: a page can send questions that no
	// check has seen and answers the chat never gave.
	Text    string
	History []Message
	// FollowUp is set, in place of Text, for a turn that the person did not
	// type: the agent says what became of an action they decided on. Such a
	// turn passes the same limits, spend caps and topic check, and counts as a
	// message. Rules.Blocked is for what people type and does not apply. The
	// product has checked that the action is this person's, decided, of this
	// conversation and not followed up before, and limits how many follow-ups
	// come one after another.
	FollowUp *FollowUp
	// System is the product's prompt. The rules are added after it.
	System string
	// Tools are the tools on offer. One that Rules.Tools does not list is
	// left out, and logged.
	Tools []agent.Tool
	// Model makes the turn's model from what passed the checks.
	Model func(ctx context.Context, p Prepared) (agent.Model, error)
	// Open opens the stream, once the limits and the spend caps have passed:
	//
	//	func() *uistream.Writer { return uistream.New(w) }
	Open func() *uistream.Writer
	// Options are agent.Run's. MaxSteps can only lower the rules' own.
	Options agent.Options
	// CallSite, Action and RunKey go on the usage rows.
	CallSite string
	Action   string
	RunKey   string
}

// Prepared is what may go to the model. Use these, not what the request held.
type Prepared struct {
	// System is Turn.System and the chat's rules.
	System string
	// Text and History are cleaned, without secrets in known shapes, and
	// History is cut to Rules.MaxHistory and Rules.MaxHistoryChars.
	Text    string
	History []Message
	// MaxTokens is Rules.MaxReplyTokens, for the model's own limit.
	MaxTokens int64
}

// Outcome is how a turn ended.
type Outcome struct {
	// Outcome is agent.Run's. End can also be EndRefused. The model calls'
	// cost is recorded already: do not record them again.
	agent.Outcome
	// Text is the message, or the FollowUp's note, as the model got it: store
	// this, not the original.
	Text string
	// Redacted is set when a secret was taken out of the message, so the
	// product can tell the person to change it.
	Redacted bool
}

// Run runs one turn. An error means that nothing was sent: Open was not
// called, and the product answers the request itself. A *Refused is a limit,
// which Refused.Write answers; any other error is the server's own.
//
// ctx is the turn's, as agent.Run's: not the request's, which ends when the
// person closes the page.
func (g *Guard) Run(ctx context.Context, t Turn) (Outcome, error) {
	if t.Person == "" || t.Model == nil || t.Open == nil {
		return Outcome{}, errors.New("guardrail: a turn needs Person, Model and Open")
	}
	tools, err := g.tools(t.Tools)
	if err != nil {
		return Outcome{}, err
	}
	for _, m := range t.History {
		if m.Role != RoleUser && m.Role != RoleAssistant && m.Role != RoleNote {
			return Outcome{}, fmt.Errorf("guardrail: a history message has the role %q", m.Role)
		}
	}
	if utf8.RuneCountInString(t.Text) > g.rules.MaxMessageChars {
		return Outcome{}, &Refused{Code: CodeTooLong}
	}
	// The limits come before the work of cleaning, which a page can make long.
	limits := g.Limits()
	release, err := g.running.take(t.Person, limits.MaxRunning, g.now)
	if err != nil {
		return Outcome{}, err
	}
	defer release()
	text, redacted, err := g.message(t)
	if err != nil {
		return Outcome{}, err
	}
	payer := payer{account: t.Person, trusted: t.Trusted, caps: limits, base: usage.Row{CallSite: t.CallSite, Action: t.Action, RunKey: t.RunKey}}
	if g.rules.Visitors {
		payer.account = VisitorAccount
	}
	if err := g.spend.check(ctx, payer); err != nil {
		return Outcome{}, err
	}
	if err := g.takeMessage(ctx, t, limits.MessagesPerDay); err != nil {
		return Outcome{}, err
	}

	history := g.history(t.History)
	run := turnRun{g: g, t: t, payer: payer, tools: tools, w: t.Open()}
	p := Prepared{System: g.system(t.System), Text: text, History: history, MaxTokens: g.rules.MaxReplyTokens}
	return Outcome{Outcome: run.do(ctx, p), Text: text, Redacted: redacted}, nil
}

// Clean is text as Run would pass it to a model: without control and
// invisible characters, and without secrets in known shapes. For text the
// product builds a prompt from itself, such as a richer history.
func (g *Guard) Clean(text string) string {
	clean, _ := g.secrets.clean(text)
	return clean
}

func (g *Guard) history(in []Message) []Message {
	left := g.rules.MaxHistoryChars
	var out []Message
	for _, m := range slices.Backward(in[max(0, len(in)-g.rules.MaxHistory):]) {
		if left <= 0 {
			break
		}
		// No longer than such a message can honestly be: a visitor's page can send anything.
		most := g.rules.MaxMessageChars
		switch m.Role {
		case RoleAssistant:
			most = g.rules.maxReplyChars()
		case RoleNote:
			// Whole or not at all: cut or cleaned again, it could lose the mark that ends its data.
			if n := utf8.RuneCountInString(m.Text); isNote(m.Text) {
				if left -= n; left >= 0 {
					out = append(out, Message{Role: RoleUser, Text: m.Text})
				}
			}
			continue
		}
		// Cleaning reads no more than it needs, with room for what it takes out.
		raw, rest := head(m.Text, 4*most)
		text, _ := g.secrets.clean(raw)
		if text = cutRest(text, min(most, left), rest); text != "" {
			out = append(out, Message{Role: m.Role, Text: text})
			left -= utf8.RuneCountInString(text)
		}
	}
	// A conversation must open with the person: providers refuse one that opens with an answer.
	for len(out) > 0 && out[len(out)-1].Role == RoleAssistant {
		out = out[:len(out)-1]
	}
	slices.Reverse(out)
	return out
}
