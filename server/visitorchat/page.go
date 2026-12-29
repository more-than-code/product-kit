package visitorchat

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/clientip"
	"github.com/more-than-code/product-kit/server/httpx"
	"github.com/more-than-code/product-kit/server/humancheck"
	"github.com/more-than-code/product-kit/server/ratelimit"
)

// Defaults for PageConfig.
const (
	DefaultMaxConversations = 500
	DefaultLife             = 30 * time.Minute
)

// maxStartBody holds a check's token, which is at most 2048 characters, and the
// page's notice.
const maxStartBody = 4 << 10

// cookieLife is how long a browser keeps the cookie: as long as a conversation
// takes messages. The server decides when it ends.
const cookieLife = 24 * time.Hour

// PageConfig is a Page's settings. Its Rules may list no tools.
type PageConfig struct {
	Config

	// Site is the one website that may show the page in a frame, such as
	// "https://www.example.com". The page must be on the same site for a
	// browser, such as https://app.example.com: the cookie is SameSite=Strict.
	Site string
	// Cookie names the cookie that holds a visitor's conversation, such as
	// "__Host-example_ask". The __Host- prefix is required: no other host, a
	// subdomain included, can then set it.
	Cookie string
	// HumanCheck passes a visitor before a conversation starts, and Action is
	// the name its form gives the check. Give it a name that no other form of
	// the product has, so that a pass for one is no pass for another.
	HumanCheck humancheck.Checker
	Action     string
	// StartsPerAddress is how many conversations one address may start in a UTC day.
	// Optional: 0 is no count. HumanCheck is then all that keeps one visitor from
	// filling MaxConversations, which ends the conversations of others.
	StartsPerAddress int
	// MaxConversations is how many are kept. When there is one more, the one
	// that was quiet for longest ends. Zero is DefaultMaxConversations.
	MaxConversations int
	// Life is how long a conversation is kept after its last message, 24 hours
	// at most. Zero is DefaultLife.
	Life time.Duration
}

// Page is a questions chat with its conversations and routes. Safe for
// concurrent use.
type Page struct {
	chat  *Chat
	cfg   PageConfig
	start ratelimit.Rule

	mu    sync.Mutex
	talks map[key]*held
}

// key is the hash of a cookie's value: the value itself is not kept.
type key [sha256.Size]byte

type held struct {
	*Conversation
	used time.Time
	gone *time.Timer
}

// NewPage checks the settings and returns their Page. Make it when the server
// starts, and do not start on an error.
func NewPage(c PageConfig) (*Page, error) {
	c.MaxConversations = cmp.Or(c.MaxConversations, DefaultMaxConversations)
	c.Life = cmp.Or(c.Life, DefaultLife)
	var missing []string
	need := func(ok bool, what string) {
		if !ok {
			missing = append(missing, what)
		}
	}
	need(len(c.Rules.Tools) == 0, "Rules without Tools (a page has none)")
	need(isOrigin(c.Site), `Site ("https://www.example.com", with no path)`)
	need(strings.HasPrefix(c.Cookie, "__Host-") && len(c.Cookie) > len("__Host-") && (&http.Cookie{Name: c.Cookie}).Valid() == nil, "Cookie with the prefix __Host-")
	need(c.Off || c.HumanCheck != nil, "HumanCheck (or Off)")
	need(c.Action != "", "Action")
	need(c.StartsPerAddress >= 0, "StartsPerAddress of 0 or more")
	need(c.MaxConversations > 0, "MaxConversations of 0 or more")
	need(c.Life > 0 && c.Life <= cookieLife, "Life of 24 hours at most")
	if c.Counts != nil {
		_, counter := c.Counts.(ratelimit.Counter)
		need(counter, "Counts that are a ratelimit.Counter")
	}
	if err := refusal(c.Rules.Name, missing); err != nil {
		return nil, err
	}
	chat, err := New(c.Config)
	if err != nil {
		return nil, err
	}
	return &Page{
		chat: chat, cfg: c, talks: map[key]*held{},
		start: ratelimit.Rule{Kind: "chat-" + c.Rules.Name + "-start", Window: 24 * time.Hour, Limit: c.StartsPerAddress},
	}, nil
}

// On says whether the chat answers, for the page to know before it shows one.
func (p *Page) On() bool { return p.chat.On() }

// Mount adds the page's routes to mux, under a path such as "/api/ask":
//
//	GET  /api/ask/conversation what the page shows when it opens (Chat.Read)
//	POST /api/ask/start        {"turnstile", "keep", "language"}: the human check, then a new conversation
//	POST /api/ask              {"turn_id", "text", "retry", "keep", "language"}: a message, answered as a stream
//	POST /api/ask/{turn}/stop  stops that answer
//	POST /api/ask/forget       "Don't keep this chat" (Chat.Forget)
//
// Each POST refuses a request that the chat's own page did not send. keep and
// language are for Config.Keep, and optional without it (Chat.Turn).
func (p *Page) Mount(mux *http.ServeMux, path string) {
	mux.HandleFunc("GET "+path+"/conversation", func(w http.ResponseWriter, r *http.Request) {
		p.chat.Read(w, r, p.held(p.cookie(r)))
	})
	mux.HandleFunc("POST "+path+"/forget", func(w http.ResponseWriter, r *http.Request) {
		p.chat.Forget(w, r, p.held(p.cookie(r)))
	})
	mux.HandleFunc("POST "+path+"/start", p.begin)
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		if p.chat.allowed(w, r) {
			p.chat.turn(w, r, func() *Conversation { return p.of(p.cookie(r)) }, nil)
		}
	})
	mux.HandleFunc("POST "+path+"/{turn}/stop", func(w http.ResponseWriter, r *http.Request) {
		if p.chat.allowed(w, r) { // before of, which keeps the conversation alive
			p.chat.stop(w, r, p.of(p.cookie(r)))
		}
	})
}

// begin is POST …/start.
func (p *Page) begin(w http.ResponseWriter, r *http.Request) {
	if !p.chat.allowed(w, r) {
		return
	}
	var body struct {
		Token string `json:"turnstile"`
		notice
	}
	if !readBody(w, r, maxStartBody, &body) {
		return
	}
	if p.cfg.Off {
		httpx.WriteError(w, http.StatusServiceUnavailable, "chat_off", nil)
		return
	}
	if clientip.Key(p.cfg.Client.Addr(r)) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", nil)
		return
	}
	address := p.chat.address(r)
	// Look at the count before the check and take from it after, so that a check
	// that fails costs nobody a conversation.
	if p.start.Limit > 0 {
		if full, wait, err := p.chat.limits.Blocked(r.Context(), p.start, address); err != nil || full {
			p.tooMany(w, wait, err)
			return
		}
	}
	switch passed, err := p.cfg.HumanCheck.Check(r.Context(), p.cfg.Action, body.Token); {
	case err != nil:
		p.chat.cfg.Log.Error("the human check could not be made", "chat", p.cfg.Rules.Name, "err", err)
		httpx.WriteError(w, http.StatusServiceUnavailable, "unavailable", nil)
		return
	case !passed:
		httpx.WriteError(w, http.StatusForbidden, "check_failed", nil)
		return
	}
	if p.start.Limit > 0 {
		if ok, wait, err := p.chat.limits.Allow(r.Context(), p.start, address); err != nil || !ok {
			p.tooMany(w, wait, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: p.cfg.Cookie, Value: p.open(p.cookie(r), body.notice), Path: "/", MaxAge: int(cookieLife.Seconds()),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
	httpx.WriteJSON(w, http.StatusOK, struct{}{})
}

func (p *Page) tooMany(w http.ResponseWriter, wait time.Duration, err error) {
	if err != nil {
		p.chat.uncounted(w, err)
		return
	}
	w.Header().Set("Retry-After", ratelimit.RetryAfter(wait))
	httpx.WriteError(w, http.StatusTooManyRequests, "rate_limited", nil)
}

func (p *Page) cookie(r *http.Request) string {
	c, err := r.Cookie(p.cfg.Cookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// open starts a conversation in place of the browser's old one and returns its
// secret.
func (p *Page) open(old string, n notice) string {
	secret := rand.Text() + rand.Text()
	k := key(sha256.Sum256([]byte(secret)))
	p.mu.Lock()
	defer p.mu.Unlock()
	p.drop(sha256.Sum256([]byte(old)))
	if len(p.talks) >= p.cfg.MaxConversations {
		var quiet key
		var since time.Time
		for k, t := range p.talks {
			if since.IsZero() || t.used.Before(since) {
				quiet, since = k, t.used
			}
		}
		p.drop(quiet)
	}
	t := &held{Conversation: NewConversation(), used: time.Now()}
	t.heed(p.chat, n)
	t.gone = time.AfterFunc(p.cfg.Life, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.talks[k] == t && time.Since(t.used) >= p.cfg.Life {
			p.drop(k)
		}
	})
	p.talks[k] = t
	return secret
}

// drop needs p.mu.
func (p *Page) drop(k key) {
	if t := p.talks[k]; t != nil {
		t.gone.Stop()
		t.End()
		delete(p.talks, k)
	}
}

// of is the browser's own conversation, or nil. Asking for it keeps it.
func (p *Page) of(secret string) *Conversation {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.talks[sha256.Sum256([]byte(secret))]
	if t == nil {
		return nil
	}
	t.used = time.Now()
	t.gone.Reset(p.cfg.Life)
	return t.Conversation
}

// held is of without keeping the conversation any longer: a page that reads it
// is no message.
func (p *Page) held(secret string) *Conversation {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t := p.talks[sha256.Sum256([]byte(secret))]; t != nil {
		return t.Conversation
	}
	return nil
}

// Framed wraps the handler of the chat's own page, and of nothing else: only
// Site may show it in a frame. It replaces what the page's own policy says about
// frames (frame-ancestors) and leaves the rest of the policy as it is, and it
// takes out X-Frame-Options, which knows only everybody or nobody.
func (p *Page) Framed(page http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f := &framed{ResponseWriter: w, site: p.cfg.Site}
		page.ServeHTTP(f, r)
		f.settle()
	})
}

// framed sets the headers as they are sent, after the page has set its own.
type framed struct {
	http.ResponseWriter
	site string
	sent bool
}

func (f *framed) settle() {
	if f.sent {
		return
	}
	h := f.Header()
	h.Del("X-Frame-Options")
	policies := []string{"frame-ancestors " + f.site}
	for _, line := range h.Values("Content-Security-Policy") {
		for policy := range strings.SplitSeq(line, ",") {
			var rest []string
			for directive := range strings.SplitSeq(policy, ";") {
				directive = strings.TrimSpace(directive)
				if name := strings.Fields(directive); len(name) > 0 && !strings.EqualFold(name[0], "frame-ancestors") {
					rest = append(rest, directive)
				}
			}
			if len(rest) > 0 {
				policies = append(policies, strings.Join(rest, "; "))
			}
		}
	}
	h["Content-Security-Policy"] = policies
}

func (f *framed) WriteHeader(status int) {
	f.settle()
	f.sent = f.sent || status >= 200
	f.ResponseWriter.WriteHeader(status)
}

func (f *framed) Write(b []byte) (int, error) {
	f.settle()
	f.sent = true
	return f.ResponseWriter.Write(b)
}

// Flush sends the headers, so they must be right by then.
func (f *framed) Flush() {
	f.settle()
	f.sent = true
	_ = http.NewResponseController(f.ResponseWriter).Flush()
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (f *framed) Unwrap() http.ResponseWriter { return f.ResponseWriter }
