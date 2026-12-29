package visitorchat

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	mathrand "math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/httpx"
	"github.com/more-than-code/product-kit/server/privatetext"
)

// Limits of what a Keeper holds and hands over.
const (
	// MaxKeptQuestions and MaxKeptBytes bound one conversation. A question that
	// does not fit is left out of it with its answer.
	MaxKeptQuestions = 40
	MaxKeptBytes     = 64 << 10

	DefaultMaxWait         = 6 * time.Hour
	DefaultMaxWaiting      = 200
	DefaultMaxWaitingBytes = 10 << 20

	saveTries   = 3
	saveTimeout = 30 * time.Second
	savePause   = 5 * time.Minute
)

// How a question of a kept conversation ended.
const (
	KeptAnswered = "answered"
	KeptRefused  = "refused" // off the chat's topics
	KeptStopped  = "stopped" // by the visitor, or with the conversation
	KeptFailed   = "failed"
)

// Kept is one ended conversation, for the product to store. It holds nothing
// about who had it: no address, no cookie, no time.
type Kept struct {
	// ID is random and made for this hand-over. A Save that is tried again
	// brings the same one, so store it once.
	ID   string `json:"id"`
	Chat string `json:"chat"` // Rules.Name
	// Language is the page's, one of KeepConfig.Languages, or "" when the page
	// named none of them.
	Language string     `json:"language"`
	Turns    []KeptTurn `json:"turns"`
	// Dropped is how many conversations were lost since the last one that was
	// saved: there was no room for them, or Save failed.
	Dropped int `json:"dropped"`
}

// KeptTurn is one question and what came back, cleaned.
type KeptTurn struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
	End      string `json:"end"` // KeptAnswered and the others
}

// KeepConfig is a Keeper's settings.
type KeepConfig struct {
	// Save stores one conversation. It is called for one at a time, never while
	// a visitor waits, and three times at most for each.
	Save func(context.Context, Kept) error
	// Clean takes private details out of every question and answer first.
	Clean *privatetext.Cleaner
	// Days is how long the product keeps a conversation, which the page tells
	// the visitor. Deleting it then is the product's.
	Days int
	// Languages are the pages' languages, as <html lang> has them ("en",
	// "zh-TW"). Optional.
	Languages []string
	// MaxWait is the longest that an ended conversation waits: each waits a
	// random time, so that its arrival does not say when it was written. Zero is
	// DefaultMaxWait.
	MaxWait time.Duration
	// MaxWaiting and MaxWaitingBytes bound what waits. Zero is
	// DefaultMaxWaiting and DefaultMaxWaitingBytes.
	MaxWaiting      int
	MaxWaitingBytes int
	// Log is told of a Save that failed, never of a text. Nil uses slog.Default.
	Log *slog.Logger
}

// Keeper hands ended conversations to the product, which keeps them for a while
// to learn what visitors ask. One Keeper can serve several chats (Config.Keep).
// It starts switched off. Safe for concurrent use.
//
// A conversation is handed over only when every start and every message of it
// said that its page showed the notice about keeping, and nobody chose "Don't
// keep this chat". One that is open when the process ends is lost.
type Keeper struct {
	cfg  KeepConfig
	turn chan struct{} // holds one while Save runs

	mu      sync.Mutex
	on      bool
	closed  bool
	waiting map[*waiting]struct{}
	bytes   int
	dropped int
}

type waiting struct {
	Kept
	size  int
	tries int
	timer *time.Timer
}

// NewKeeper checks the settings and returns their Keeper, switched off.
func NewKeeper(c KeepConfig) (*Keeper, error) {
	c.MaxWait = cmp.Or(c.MaxWait, DefaultMaxWait)
	c.MaxWaiting = cmp.Or(c.MaxWaiting, DefaultMaxWaiting)
	c.MaxWaitingBytes = cmp.Or(c.MaxWaitingBytes, DefaultMaxWaitingBytes)
	switch {
	case c.Save == nil || c.Clean == nil:
		return nil, errors.New("visitorchat: a Keeper needs Save and Clean")
	case c.Days <= 0:
		return nil, errors.New("visitorchat: a Keeper needs Days, which its page tells the visitor")
	case c.MaxWait < 0 || c.MaxWaiting < 0 || c.MaxWaitingBytes < 0:
		return nil, errors.New("visitorchat: a Keeper's limits must not be negative")
	}
	if c.Log == nil {
		c.Log = slog.Default()
	}
	c.Languages = slices.Clone(c.Languages)
	return &Keeper{cfg: c, turn: make(chan struct{}, 1), waiting: map[*waiting]struct{}{}}, nil
}

// Switch turns the keeping on or off. Off drops what waits. The pages follow
// when they next read their conversation; until then what they send still says
// which notice they show.
func (k *Keeper) Switch(on bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.on = on && !k.closed
	if !k.on {
		for w := range k.waiting {
			k.remove(w)
		}
		k.dropped = 0
	}
}

// On says whether conversations are kept now.
func (k *Keeper) On() bool {
	if k == nil {
		return false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.on
}

// Close hands over what waits, at once and with one try for each, and takes
// nothing more. Call it when the server stops, after its last request. It
// returns ctx's error when ctx ends first, and the rest is then lost.
func (k *Keeper) Close(ctx context.Context) error {
	k.mu.Lock()
	k.closed = true
	var all []*waiting
	for w := range k.waiting {
		w.timer.Stop()
		all = append(all, w)
	}
	k.mu.Unlock()
	for _, w := range all {
		if err := k.save(ctx, w); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// add puts an ended conversation in the waiting line. It is quick: the caller
// can hold a lock.
func (k *Keeper) add(kept Kept, size int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.on || k.closed {
		return
	}
	if len(k.waiting) >= k.cfg.MaxWaiting || k.bytes+size > k.cfg.MaxWaitingBytes {
		k.dropped++
		return
	}
	w := &waiting{Kept: kept, size: size}
	k.waiting[w] = struct{}{}
	k.bytes += size
	w.timer = time.AfterFunc(mathrand.N(k.cfg.MaxWait+1), func() { _ = k.save(context.Background(), w) })
}

// remove needs k.mu.
func (k *Keeper) remove(w *waiting) {
	if _, held := k.waiting[w]; held {
		w.timer.Stop()
		delete(k.waiting, w)
		k.bytes -= w.size
	}
}

// save hands w over. Its error is only ctx's.
func (k *Keeper) save(ctx context.Context, w *waiting) error {
	select {
	case k.turn <- struct{}{}:
		defer func() { <-k.turn }()
	case <-ctx.Done():
		return ctx.Err()
	}
	k.mu.Lock()
	_, held := k.waiting[w]
	dropped := k.dropped
	k.mu.Unlock()
	if !held { // switched off, or saved while this one waited for its turn
		return nil
	}
	kept := w.Kept
	kept.Dropped, kept.Turns = dropped, k.clean(w.Turns)
	ctx, cancel := context.WithTimeout(ctx, saveTimeout)
	defer cancel()
	err := k.cfg.Save(ctx, kept)

	k.mu.Lock()
	defer k.mu.Unlock()
	if _, held := k.waiting[w]; !held { // switched off meanwhile
		return nil
	}
	if err == nil {
		k.remove(w)
		k.dropped -= dropped
		return nil
	}
	// The error can hold the text, so only its type is logged.
	w.tries++
	k.cfg.Log.Error("a visitor's conversation could not be saved", "chat", w.Chat, "try", w.tries, "type", fmt.Sprintf("%T", err))
	if k.closed || w.tries >= saveTries {
		k.remove(w)
		k.dropped++
		return nil
	}
	w.timer.Reset(savePause)
	return nil
}

// clean is turns without private details, in MaxKeptBytes: a mark can be longer
// than what it stands for.
func (k *Keeper) clean(turns []KeptTurn) []KeptTurn {
	out := make([]KeptTurn, 0, len(turns))
	size := 0
	for _, t := range turns {
		t.Question, t.Answer = k.cfg.Clean.Clean(t.Question), k.cfg.Clean.Clean(t.Answer)
		if size += len(t.Question) + len(t.Answer); size > MaxKeptBytes {
			break
		}
		out = append(out, t)
	}
	return out
}

// record is what a Conversation holds for its Keeper, beside the messages that
// the model reads, which leave out refused questions and forget old ones.
type record struct {
	by       *Keeper
	chat     string
	language string
	no       bool // not to be kept, for good
	left     bool // it is out of the visitor's hands
	turns    []KeptTurn
	asked    []string // the turn id of each
	size     int
}

// notice is what a page says with a start and each message.
type notice struct {
	// Keep is true when the page shows the notice about keeping, false when the
	// visitor said no, and missing on a page that knows nothing of it.
	Keep *bool `json:"keep"`
	// Language is the page's.
	Language string `json:"language"`
}

// heed takes in what the page said with a start or a message.
func (t *Conversation) heed(c *Chat, n notice) {
	k := c.cfg.Keep
	if k == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.kept.by, t.kept.chat = k, c.cfg.Rules.Name
	if slices.Contains(k.cfg.Languages, n.Language) {
		t.kept.language = n.Language
	}
	if n.Keep == nil || !*n.Keep {
		t.refuse()
	}
}

// refuse needs t.mu.
func (t *Conversation) refuse() {
	t.kept.no, t.kept.turns, t.kept.asked, t.kept.size = true, nil, nil, 0
}

// forget is false when the conversation has left already.
func (t *Conversation) forget() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.kept.left {
		return false
	}
	t.refuse()
	return true
}

func (t *Conversation) refused() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.kept.no
}

// recordTurn adds a question and its answer, in place of the last ones when it
// was asked again.
func (t *Conversation) recordTurn(turn string, kept KeptTurn, retry bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := &t.kept
	if r.by == nil || r.no || r.left {
		return
	}
	if n := len(r.turns) - 1; n >= 0 && (r.asked[n] == turn || retry && r.turns[n].Question == kept.Question) {
		r.size -= r.turns[n].bytes()
		r.turns, r.asked = r.turns[:n], r.asked[:n]
	}
	if len(r.turns) >= MaxKeptQuestions || r.size+kept.bytes() > MaxKeptBytes {
		return
	}
	r.turns, r.asked = append(r.turns, kept), append(r.asked, turn)
	r.size += kept.bytes()
}

func (t KeptTurn) bytes() int { return len(t.Question) + len(t.Answer) }

// leave hands an ended conversation to its Keeper, once, and only when no
// answer is still being written.
func (t *Conversation) leave() {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := &t.kept
	if t.over.Err() == nil || len(t.running) > 0 || r.left {
		return
	}
	r.left = true
	if r.by != nil && !r.no && len(r.turns) > 0 {
		r.by.add(Kept{ID: rand.Text(), Chat: r.chat, Language: r.language, Turns: r.turns}, r.size)
	}
	r.turns, r.asked = nil, nil
}

// What a page is told about keeping: "off" when nothing is kept, "on" when this
// conversation will be, and "no" when it will not.
const (
	keepOff = "off"
	keepOn  = "on"
	keepNo  = "no"
)

// Forget answers POST …/forget, "Don't keep this chat": nothing of t is handed
// over, whatever its pages say later. It answers no_session for a conversation
// that has ended, which it is too late for. t is nil when the request belongs to
// none.
func (c *Chat) Forget(w http.ResponseWriter, r *http.Request, t *Conversation) {
	if c.allowed(w, r) {
		c.forget(w, t)
	}
}

func (c *Chat) forget(w http.ResponseWriter, t *Conversation) {
	if t == nil || !t.forget() {
		httpx.WriteError(w, http.StatusUnauthorized, "no_session", nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"keep": keepNo})
}

// Read answers GET …/conversation with what a page shows when it opens: the
// messages of t that the model still reads, in the web package's form, and
// whether t is kept. A refused question is not among them. One whose answer is
// still being written stands in "running", and the page asks again until it is
// not there any more. t is nil when the request belongs to no conversation,
// which has no messages; it comes from the product's session, never from the
// request.
func (c *Chat) Read(w http.ResponseWriter, r *http.Request, t *Conversation) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", http.MethodGet)
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	answer := struct {
		Messages []shown `json:"messages"`
		Running  *asked  `json:"running,omitempty"`
		Keep     string  `json:"keep"`
		Days     int     `json:"keep_days,omitempty"`
	}{Messages: []shown{}, Keep: keepOff}
	if t != nil {
		answer.Messages, answer.Running = t.shown()
	}
	if !c.cfg.Off && c.cfg.Keep.On() {
		answer.Keep, answer.Days = keepOn, c.cfg.Keep.cfg.Days
		if t != nil && t.refused() {
			answer.Keep = keepNo
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, answer)
}

// shown is a message in the form that the web package's ChatSession takes.
type shown struct {
	ID       string            `json:"id"`
	Role     string            `json:"role"`
	Parts    []shownPart       `json:"parts"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

type shownPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func (t *Conversation) shown() ([]shown, *asked) {
	t.mu.Lock()
	defer t.mu.Unlock()
	messages := t.messages
	if a := t.asking; a != nil {
		messages = t.earlier(a.Turn, a.Text, a.retry)
	}
	out := make([]shown, 0, len(messages))
	for _, m := range messages {
		s := shown{ID: m.turn, Role: m.Role, Parts: []shownPart{}}
		if m.Role == "user" {
			s.ID += ":question" // the answer has the turn's id, as in the stream
		}
		if strings.TrimSpace(m.Text) != "" {
			s.Parts = append(s.Parts, shownPart{"text", m.Text})
		}
		if m.end != "" {
			s.Metadata = map[string]string{"end": m.end}
		}
		out = append(out, s)
	}
	return out, t.asking
}
