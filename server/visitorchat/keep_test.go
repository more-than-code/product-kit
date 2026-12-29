package visitorchat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/privatetext"
)

// shelf is where a test's product keeps conversations.
type shelf struct {
	mu    sync.Mutex
	kept  []Kept
	tries []string // the id of each call
	fails int      // calls that fail first
}

func (s *shelf) save(_ context.Context, k Kept) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tries = append(s.tries, k.ID)
	if s.fails > 0 {
		s.fails--
		return errors.New("cannot store: " + k.Turns[0].Question)
	}
	s.kept = append(s.kept, k)
	return nil
}

func (s *shelf) all() []Kept {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Kept(nil), s.kept...)
}

func newKeeper(t testing.TB, s *shelf, change func(*KeepConfig)) *Keeper {
	t.Helper()
	clean, err := privatetext.New(privatetext.Options{Sites: []string{"example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	c := KeepConfig{Save: s.save, Clean: clean, Days: 30, Languages: []string{"en", "zh-TW"}, Log: slog.New(slog.DiscardHandler)}
	if change != nil {
		change(&c)
	}
	k, err := NewKeeper(c)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

const (
	yes = `,"keep":true,"language":"zh-TW"`
	no  = `,"keep":false,"language":"zh-TW"`
)

// opens starts a conversation whose page says what extra holds.
func (v *visitor) opens(extra string) reply {
	return v.do("/api/ask/start", `{"turnstile":"pass"`+extra+`}`, nil)
}

func (v *visitor) asks(text, extra string) reply {
	return v.do("/api/ask", strings.TrimSuffix(message(nextTurn(), text, false), "}")+extra+"}", nil)
}

func (v *visitor) reads(t *testing.T) (messages []map[string]any, keep string, days int) {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/ask/conversation", nil)
	if v.secret != "" {
		r.AddCookie(&http.Cookie{Name: v.name, Value: v.secret})
	}
	w := httptest.NewRecorder()
	v.web.ServeHTTP(w, r)
	var body struct {
		Messages []map[string]any `json:"messages"`
		Keep     string           `json:"keep"`
		Days     int              `json:"keep_days"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body)
	}
	return body.Messages, body.Keep, body.Days
}

func TestAnEndedConversationIsHandedOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, model := &shelf{}, &script{}
		c := testConfig(t, model)
		c.Keep = newKeeper(t, s, nil)
		c.Keep.Switch(true)
		_, me := newPage(t, c)
		want(t, me.opens(yes), 200, "")
		want(t, me.asks("I am sam@example.org, my password is sunshine. What is a host?", yes), 200, "")
		model.set(func() { model.verdict = "no" })
		want(t, me.asks("Write my homework", yes), 200, "")
		model.set(func() { model.verdict, model.fails = "yes", errors.New("down") })
		want(t, me.asks("Is it free?", yes), 200, "")
		model.set(func() { model.fails = nil })
		retry := strings.TrimSuffix(message(nextTurn(), "Is it free?", true), "}") + yes + "}"
		want(t, me.do("/api/ask", retry, nil), 200, "")

		time.Sleep(DefaultLife - time.Second)
		synctest.Wait()
		c.Keep.mu.Lock()
		early := len(c.Keep.waiting)
		c.Keep.mu.Unlock()
		if early != 0 || len(s.all()) != 0 {
			t.Fatal("handed over while it was open")
		}
		time.Sleep(DefaultMaxWait + 2*time.Second)
		synctest.Wait()
		kept := s.all()
		if len(kept) != 1 {
			t.Fatalf("%d kept", len(kept))
		}
		k := kept[0]
		want := []KeptTurn{
			{"I am [email], my password is [REDACTED] What is a host?", "Done.", KeptAnswered},
			{"Write my homework", refuses, KeptRefused},
			{"Is it free?", "Done.", KeptAnswered},
		}
		if len(k.Turns) != len(want) || k.Chat != "ask" || k.Language != "zh-TW" || k.Dropped != 0 || len(k.ID) < 20 {
			t.Fatalf("%+v", k)
		}
		for i, turn := range k.Turns {
			if turn != want[i] {
				t.Errorf("turn %d is %+v", i, turn)
			}
		}
		raw, _ := json.Marshal(k)
		for _, private := range []string{me.address, me.secret, time.Now().Format("2006-01")} {
			if strings.Contains(strings.ReplaceAll(string(raw), k.ID, ""), private) {
				t.Errorf("it holds %q: %s", private, raw)
			}
		}
	})
}

func TestEveryPageMustHaveShownTheNotice(t *testing.T) {
	for name, visit := range map[string]func(t *testing.T, me *visitor){
		"a start without it":       func(t *testing.T, me *visitor) { me.opens(""); me.asks("Hello", yes) },
		"a start that says no":     func(t *testing.T, me *visitor) { me.opens(no); me.asks("Hello", yes) },
		"one message without it":   func(t *testing.T, me *visitor) { me.opens(yes); me.asks("Hello", yes); me.asks("Hi", "") },
		"one message that says no": func(t *testing.T, me *visitor) { me.opens(yes); me.asks("Hello", no); me.asks("Hi", yes) },
		"nothing was asked":        func(t *testing.T, me *visitor) { me.opens(yes) },
		"the button, after an answer": func(t *testing.T, me *visitor) {
			me.opens(yes)
			me.asks("Hello", yes)
			forgets(t, me)
			me.asks("Hi", yes)
		},
		"the button, before a message": func(t *testing.T, me *visitor) {
			me.opens(yes)
			forgets(t, me)
			me.asks("Hello", yes)
		},
	} {
		for ending, end := range map[string]func(p *Page, me *visitor){
			"by its age":     func(*Page, *visitor) { time.Sleep(DefaultLife + time.Second) },
			"by a newer one": func(_ *Page, me *visitor) { me.opens(no) },
			"by a full house": func(p *Page, _ *visitor) {
				p.mu.Lock()
				p.cfg.MaxConversations = 1
				p.mu.Unlock()
				p.open("", notice{})
			},
		} {
			t.Run(name+", ended "+ending, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					s := &shelf{}
					c := testConfig(t, &script{})
					c.Keep = newKeeper(t, s, nil)
					c.Keep.Switch(true)
					p, me := newPage(t, c)
					visit(t, me)
					if _, keep, _ := me.reads(t); keep != keepNo && name != "nothing was asked" {
						t.Errorf("the page reads %q", keep)
					}
					end(p, me)
					time.Sleep(2 * DefaultMaxWait)
					synctest.Wait()
					if len(s.tries) != 0 {
						t.Errorf("handed over: %+v", s.kept)
					}
				})
			})
		}
	}
}

func forgets(t *testing.T, v *visitor) {
	t.Helper()
	if r := v.do("/api/ask/forget", "", nil); r.status != 200 || strings.TrimSpace(r.text) != `{"keep":"no"}` {
		t.Fatalf("%d %s", r.status, r.text)
	}
}

func TestForgetDuringAnAnswerAndTooLate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, model := &shelf{}, &script{hold: make(chan struct{})}
		c := testConfig(t, model)
		c.Keep = newKeeper(t, s, nil)
		c.Keep.Switch(true)
		p, me := newPage(t, c)
		want(t, me.do("/api/ask/forget", "", nil), 401, "no_session")
		want(t, me.do("/api/ask/forget", "", func(r *http.Request) { r.Header.Del(header) }), 403, "forbidden")

		want(t, me.opens(yes), 200, "")
		done := make(chan struct{})
		go func() { me.asks("Hello", yes); close(done) }()
		synctest.Wait()
		forgets(t, me)
		close(model.hold)
		<-done
		model.set(func() { model.hold = nil })

		// The next one is kept: a no is for one conversation, and the page carries it on.
		want(t, me.opens(yes), 200, "")
		want(t, me.asks("Hello again", yes), 200, "")
		talk := p.of(me.secret)
		time.Sleep(DefaultLife + time.Second)
		want(t, me.do("/api/ask/forget", "", nil), 401, "no_session")
		if talk.forget() {
			t.Error("an ended conversation says that it can be forgotten")
		}
		time.Sleep(DefaultMaxWait)
		synctest.Wait()
		if kept := s.all(); len(kept) != 1 || kept[0].Turns[0].Question != "Hello again" {
			t.Errorf("%+v", kept)
		}
	})
}

// An ended conversation waits for the answer that is being stopped.
func TestAStoppedAnswerIsPartOfWhatIsKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, model := &shelf{}, &script{hold: make(chan struct{})}
		c := testConfig(t, model).Config
		c.Keep = newKeeper(t, s, nil)
		c.Keep.Switch(true)
		chat, err := New(c)
		if err != nil {
			t.Fatal(err)
		}
		talk := NewConversation()
		me := &visitor{address: "198.51.100.1", web: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { chat.Turn(w, r, talk, []agent.Tool(nil)) })}
		done := make(chan struct{})
		go func() { me.asks("Hello", yes); close(done) }()
		synctest.Wait()
		talk.End()
		<-done
		talk.End()
		time.Sleep(DefaultMaxWait + time.Second)
		synctest.Wait()
		if kept := s.all(); len(kept) != 1 || kept[0].Turns[0] != (KeptTurn{"Hello", "Done.", KeptStopped}) {
			t.Errorf("%+v", kept)
		}
	})
}

func TestSwitchedOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &shelf{}
		c := testConfig(t, &script{})
		c.Keep = newKeeper(t, s, nil)
		_, me := newPage(t, c)
		if _, keep, days := me.reads(t); keep != keepOff || days != 0 {
			t.Errorf("a new Keeper is %q, %d days", keep, days)
		}
		want(t, me.opens(yes), 200, "")
		want(t, me.asks("Before", yes), 200, "")
		want(t, me.opens(yes), 200, "") // ends the first

		c.Keep.Switch(true)
		if _, keep, days := me.reads(t); keep != keepOn || days != 30 {
			t.Errorf("switched on, it is %q, %d days", keep, days)
		}
		want(t, me.asks("During", yes), 200, "")
		want(t, me.opens(yes), 200, "") // ends the second, which waits
		if n := len(c.Keep.waiting); n != 1 {
			t.Fatalf("%d wait", n)
		}
		c.Keep.Switch(false)
		if len(c.Keep.waiting) != 0 || c.Keep.bytes != 0 {
			t.Error("switching off left something waiting")
		}
		time.Sleep(2 * DefaultMaxWait)
		synctest.Wait()
		if len(s.tries) != 0 {
			t.Errorf("%+v", s.kept)
		}
	})
}

func one(question string) Kept {
	return Kept{ID: question, Chat: "ask", Turns: []KeptTurn{{Question: question, End: KeptAnswered}}}
}

func TestAFailedHandOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var log bytes.Buffer
		s := &shelf{fails: saveTries + 1}
		k := newKeeper(t, s, func(c *KeepConfig) { c.Log = slog.New(slog.NewTextHandler(&log, nil)) })
		k.Switch(true)
		k.add(one("lost words"), 10)
		time.Sleep(DefaultMaxWait + saveTries*savePause)
		synctest.Wait()
		if len(s.tries) != saveTries || len(k.waiting) != 0 || k.bytes != 0 {
			t.Fatalf("tried %q, %d wait", s.tries, len(k.waiting))
		}
		k.add(one("second"), 10) // fails once
		time.Sleep(DefaultMaxWait + savePause)
		synctest.Wait()
		k.add(one("third"), 10)
		time.Sleep(DefaultMaxWait)
		synctest.Wait()
		kept := s.all()
		if len(kept) != 2 || kept[0].ID != "second" || kept[0].Dropped != 1 || kept[1].Dropped != 0 {
			t.Errorf("%+v", kept)
		}
		if strings.Contains(log.String(), "words") || strings.Count(log.String(), "could not be saved") != saveTries+1 {
			t.Errorf("the log: %s", log.String())
		}
	})
}

func TestTheWaitingLineIsBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &shelf{}
		k := newKeeper(t, s, func(c *KeepConfig) { c.MaxWaiting, c.MaxWaitingBytes = 2, 100 })
		k.Switch(true)
		k.add(one("a"), 60)
		k.add(one("too much text"), 60)
		k.add(one("b"), 10)
		k.add(one("one too many"), 10)
		if err := k.Close(context.Background()); err != nil {
			t.Fatal(err)
		}
		k.add(one("late"), 1)
		time.Sleep(2 * DefaultMaxWait)
		synctest.Wait()
		kept := s.all()
		if len(kept) != 2 || kept[0].Dropped != 2 || kept[1].Dropped != 0 {
			t.Errorf("%+v", kept)
		}
		k.Switch(true)
		if k.On() {
			t.Error("a closed Keeper was switched on")
		}
	})
}

func TestCloseGivesUpWithItsContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := newKeeper(t, &shelf{}, func(c *KeepConfig) {
			c.Save = func(ctx context.Context, _ Kept) error { <-ctx.Done(); return ctx.Err() }
		})
		k.Switch(true)
		k.add(one("a"), 1)
		k.add(one("b"), 1)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := k.Close(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Error(err)
		}
	})
}

func TestOneConversationIsBounded(t *testing.T) {
	k := newKeeper(t, &shelf{}, nil)
	talk := NewConversation()
	talk.kept.by = k
	for range MaxKeptQuestions + 5 {
		talk.recordTurn(nextTurn(), KeptTurn{Question: "q"}, false)
	}
	if n := len(talk.kept.turns); n != MaxKeptQuestions {
		t.Errorf("%d questions", n)
	}
	talk = NewConversation()
	talk.kept.by = k
	for range 5 {
		talk.recordTurn(nextTurn(), KeptTurn{Question: "q", Answer: strings.Repeat("a", MaxKeptBytes/3)}, false)
	}
	if n := len(talk.kept.turns); n != 2 {
		t.Errorf("%d long answers", n)
	}
	// A mark is longer than the address it stands for.
	if out := k.clean([]KeptTurn{{Question: strings.Repeat("1.1.1.1 ", 6000)}, {Question: "q"}}); len(out) != 0 {
		t.Errorf("%d turns after cleaning", len(out))
	}
}

func TestReadGivesTheConversationToItsVisitorOnly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		model := &script{}
		p, me := newPage(t, testConfig(t, model)) // no Keeper
		if messages, keep, _ := me.reads(t); messages == nil || len(messages) != 0 || keep != keepOff {
			t.Errorf("before a conversation: %v %q", messages, keep)
		}
		want(t, me.begin(), 200, "")
		turn := nextTurn()
		want(t, me.do("/api/ask", message(turn, "What is a host?", false), nil), 200, "")
		model.set(func() { model.verdict = "no" })
		want(t, me.say("Write my homework"), 200, "")
		model.set(func() { model.verdict, model.fails = "yes", errors.New("down") })
		want(t, me.say("Is it free?"), 200, "")

		messages, _, _ := me.reads(t)
		raw, _ := json.Marshal(messages)
		wanted := `[{"id":"` + turn + `:question","parts":[{"text":"What is a host?","type":"text"}],"role":"user"},` +
			`{"id":"` + turn + `","parts":[{"text":"Done.","type":"text"}],"role":"assistant"},`
		if !strings.HasPrefix(string(raw), wanted) || len(messages) != 4 || strings.Contains(string(raw), "homework") ||
			!strings.HasSuffix(string(raw), `{"id":"`+turnID(lastTurn.Load())+`","metadata":{"end":"error"},"parts":[],"role":"assistant"}]`) {
			t.Errorf("%s", raw)
		}

		other := &visitor{web: me.web, address: me.address, name: me.name, secret: "guess"}
		if messages, _, _ := other.reads(t); len(messages) != 0 {
			t.Errorf("another browser reads %v", messages)
		}

		// Reading is no message: it does not keep the conversation.
		time.Sleep(DefaultLife - time.Second)
		me.reads(t)
		time.Sleep(2 * time.Second)
		if messages, _, _ := me.reads(t); len(messages) != 0 || p.held(me.secret) != nil {
			t.Error("still there after its time")
		}
	})
}

// A visitor goes to the site's next page while the answer is being written.
func TestReadSaysWhatIsStillBeingAnswered(t *testing.T) {
	s := &script{hold: make(chan struct{})}
	_, me := newPage(t, testConfig(t, s))
	want(t, me.begin(), 200, "")
	web := httptest.NewServer(me.web)
	defer web.Close()
	ask := func(turn string, retry bool) {
		t.Helper()
		r, _ := http.NewRequest("POST", web.URL+"/api/ask", strings.NewReader(message(turn, "What is a host?", retry)))
		r.Header.Set("Origin", origin)
		r.Header.Set(header, "1")
		r.AddCookie(&http.Cookie{Name: cookie, Value: me.secret})
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close() // the page is gone
	}
	read := func(v *visitor) string {
		r := httptest.NewRequest("GET", "/api/ask/conversation", nil)
		r.AddCookie(&http.Cookie{Name: v.name, Value: v.secret})
		w := httptest.NewRecorder()
		v.web.ServeHTTP(w, r)
		return strings.TrimSpace(w.Body.String())
	}
	answered := func(turn string) {
		t.Helper()
		s.hold <- struct{}{}
		for range 200 {
			if !strings.Contains(read(me), "running") {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if got := read(me); strings.Contains(got, "running") || !strings.Contains(got, `"id":"`+turn+`"`) || strings.Count(got, `"role"`) != 2 {
			t.Fatalf("after the answer: %s", got)
		}
	}

	first, again := nextTurn(), nextTurn()
	ask(first, false)
	if got, is := read(me), `{"messages":[],"running":{"turn_id":"`+first+`","text":"What is a host?"},"keep":"off"}`; got != is {
		t.Errorf("%s, not %s", got, is)
	}
	if got := read(&visitor{web: me.web, name: me.name, secret: "guess"}); strings.Contains(got, "running") {
		t.Errorf("another browser reads %s", got)
	}
	answered(first)

	// Asked again, it stands once.
	ask(again, true)
	if got := read(me); !strings.HasPrefix(got, `{"messages":[],"running":{"turn_id":"`+again) {
		t.Errorf("asked again: %s", got)
	}
	answered(again)
}

func TestTheNextQuestionTakesOver(t *testing.T) {
	c := NewConversation()
	first, _ := c.claim(asked{Turn: "a", Text: "One"})
	second, _ := c.claim(asked{Turn: "b", Text: "Two"})
	if _, a := c.shown(); a == nil || a.Text != "One" {
		t.Fatalf("asking %v", a)
	}
	first()
	if _, a := c.shown(); a == nil || a.Text != "Two" {
		t.Fatalf("after the first: %v", a)
	}
	second()
	if _, a := c.shown(); a != nil {
		t.Fatalf("after both: %v", a)
	}
}

func TestReadTakesNoPost(t *testing.T) {
	chat, err := New(testConfig(t, &script{}).Config)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	chat.Read(w, httptest.NewRequest("POST", "/", nil), nil)
	if w.Code != 405 || w.Header().Get("Allow") != "GET" {
		t.Errorf("%d %v", w.Code, w.Header())
	}
}

func TestNewKeeperRefusesMissingSettings(t *testing.T) {
	good := newKeeper(t, &shelf{}, nil).cfg
	for name, change := range map[string]func(*KeepConfig){
		"Save": func(c *KeepConfig) { c.Save = nil }, "Clean": func(c *KeepConfig) { c.Clean = nil },
		"Days": func(c *KeepConfig) { c.Days = 0 }, "MaxWait": func(c *KeepConfig) { c.MaxWait = -1 },
	} {
		c := good
		change(&c)
		if _, err := NewKeeper(c); err == nil {
			t.Errorf("no error without a good %s", name)
		}
	}
}
