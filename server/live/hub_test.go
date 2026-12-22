package live_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/httpx"
	"github.com/more-than-code/product-kit/server/live"
)

// newHub's people may listen to topics that start with their name.
func newHub(t *testing.T, edit func(*live.HubConfig)) *live.Hub {
	t.Helper()
	c := live.HubConfig{
		Person: func(r *http.Request) string { return r.Header.Get("X-Person") },
		Allow: func(r *http.Request, topic string) (bool, error) {
			if topic == "broken" {
				return false, errors.New("database")
			}
			return strings.HasPrefix(topic, r.Header.Get("X-Person")+":"), nil
		},
	}
	if edit != nil {
		edit(&c)
	}
	h, err := live.NewHub(c)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func serve(t *testing.T, h http.Handler, writeTimeout time.Duration) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(h)
	srv.Config.WriteTimeout = writeTimeout
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

type event struct {
	name string
	data map[string]any
}

type page struct {
	res    *http.Response
	events chan event // closed when the stream ends
	leave  context.CancelFunc
}

func open(t *testing.T, srv *httptest.Server, person string, topics ...string) *page {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"?"+url.Values{"topic": topics}.Encode(), nil)
	req.Header.Set("X-Person", person)
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	p := &page{res: res, events: make(chan event, 100), leave: cancel}
	go func() {
		defer close(p.events)
		defer res.Body.Close()
		var name string
		for lines := bufio.NewScanner(res.Body); lines.Scan(); {
			if v, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
				name = v
			} else if v, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				var data map[string]any
				_ = json.Unmarshal([]byte(v), &data)
				p.events <- event{name, data}
			}
		}
	}()
	return p
}

func (p *page) next(t *testing.T) (event, bool) {
	t.Helper()
	select {
	case e, ok := <-p.events:
		return e, ok
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
		return event{}, false
	}
}

func (p *page) want(t *testing.T, name string) event {
	t.Helper()
	e, ok := p.next(t)
	if !ok || e.name != name {
		t.Fatalf("event %q (open %v), want %q", e.name, ok, name)
	}
	return e
}

func publish(t *testing.T, h *live.Hub, topic, stamp string) {
	t.Helper()
	if err := h.Publish(context.Background(), topic, stamp); err != nil {
		t.Fatal(err)
	}
}

func TestSignalReachesEveryPageOfTheTopicOnly(t *testing.T) {
	h := newHub(t, nil)
	srv := serve(t, h, 0)
	one, two, other := open(t, srv, "ann", "ann:1"), open(t, srv, "ann", "ann:1", "ann:2"), open(t, srv, "bob", "bob:1")
	for _, p := range []*page{one, two, other} {
		p.want(t, "ready")
	}
	if ct := one.res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	publish(t, h, "ann:1", "s1")
	for _, p := range []*page{one, two} {
		if e := p.want(t, "change"); e.data["topic"] != "ann:1" || e.data["stamp"] != "s1" {
			t.Fatalf("change %v", e.data)
		}
	}
	publish(t, h, "bob:1", "")
	if e := other.want(t, "change"); e.data["topic"] != "bob:1" { // and not ann:1 before it
		t.Fatalf("change %v", e.data)
	}
}

func TestRefusals(t *testing.T) {
	h := newHub(t, nil)
	srv := serve(t, h, 0)
	many := make([]string, 51)
	for i := range many {
		many[i] = "ann:" + strings.Repeat("x", i+1)
	}
	for name, c := range map[string]struct {
		person string
		topics []string
		status int
		code   string
	}{
		"signed out":     {"", []string{"ann:1"}, 401, "unauthorized"},
		"no topic":       {"ann", nil, 400, "invalid_input"},
		"bad topic":      {"ann", []string{"ann:1\nevent: x"}, 400, "invalid_input"},
		"too many":       {"ann", many, 400, "invalid_input"},
		"someone else's": {"ann", []string{"bob:1"}, 404, "not_found"},
		"check failed":   {"ann", []string{"ann:1", "broken"}, 500, "internal"},
	} {
		t.Run(name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", srv.URL+"?"+url.Values{"topic": c.topics}.Encode(), nil)
			req.Header.Set("X-Person", c.person)
			res, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var body struct{ Error string }
			_ = json.NewDecoder(res.Body).Decode(&body)
			if res.StatusCode != c.status || body.Error != c.code {
				t.Fatalf("%d %q", res.StatusCode, body.Error)
			}
		})
	}
	res, err := srv.Client().Post(srv.URL, "", nil)
	if err != nil || res.StatusCode != 401 {
		t.Fatalf("signed-out POST: %v %v", res.StatusCode, err)
	}
	res.Body.Close()
}

// Another site's page must not spend the person's streams, also where the cookie would go with it.
func TestAnotherSitesPageIsRefused(t *testing.T) {
	h := newHub(t, nil)
	for site, want := range map[string]int{"cross-site": 403, "same-site": 200, "same-origin": 200} {
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // an accepted stream ends at once
		r := httptest.NewRequest("GET", "/?topic=ann:1", nil).WithContext(ctx)
		r.Header.Set("X-Person", "ann")
		r.Header.Set("Sec-Fetch-Site", site)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s: %d, want %d", site, w.Code, want)
		}
	}
}

// A page keeps its other topics when one is refused, and is told which it has.
func TestRefusedTopicIsLeftOut(t *testing.T) {
	h := newHub(t, nil)
	p := open(t, serve(t, h, 0), "ann", "bob:1", "ann:1")
	if got := p.want(t, "ready").data["topics"].([]any); len(got) != 1 || got[0] != "ann:1" {
		t.Fatalf("topics %v", got)
	}
	publish(t, h, "bob:1", "")
	publish(t, h, "ann:1", "")
	if e := p.want(t, "change"); e.data["topic"] != "ann:1" {
		t.Fatalf("heard %v", e.data)
	}
}

func TestStreamsPerPerson(t *testing.T) {
	h := newHub(t, func(c *live.HubConfig) { c.MaxStreams = 1 })
	srv := serve(t, h, 0)
	first := open(t, srv, "ann", "ann:1")
	first.want(t, "ready")
	if p := open(t, srv, "ann", "ann:1"); p.res.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("second stream: %d", p.res.StatusCode)
	}
	if p := open(t, srv, "bob", "bob:1"); p.res.StatusCode != http.StatusOK {
		t.Fatalf("someone else: %d", p.res.StatusCode)
	}
	first.leave()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if p := open(t, srv, "ann", "ann:1"); p.res.StatusCode == http.StatusOK {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the place was not given back")
		}
	}
}

// The stream outlives the server's WriteTimeout, through the kit's recorder, and ends at MaxAge;
// the connection is then good for another request.
func TestStreamAndTheServersTimeouts(t *testing.T) {
	h := newHub(t, func(c *live.HubConfig) { c.Heartbeat = 50 * time.Millisecond; c.MaxAge = 600 * time.Millisecond })
	srv := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(httpx.NewRecorder(w), r) }), 200*time.Millisecond)
	start := time.Now()
	p := open(t, srv, "ann", "ann:1")
	p.want(t, "ready")
	pings := 0
	for {
		e, ok := p.next(t)
		if !ok {
			break
		}
		if e.name == "ping" {
			pings++
		}
	}
	if lived := time.Since(start); lived < 550*time.Millisecond || pings < 5 {
		t.Fatalf("lived %v with %d pings", lived, pings)
	}
	open(t, srv, "ann", "ann:1").want(t, "ready")
}

func TestClose(t *testing.T) {
	h := newHub(t, nil)
	srv := serve(t, h, 0)
	p := open(t, srv, "ann", "ann:1")
	p.want(t, "ready")
	h.Close()
	h.Close()
	if e, ok := p.next(t); ok {
		t.Fatalf("event %v after Close", e)
	}
	if p := open(t, srv, "ann", "ann:1"); p.res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("after Close: %d", p.res.StatusCode)
	}
}

// stuck is a page that stops reading: Write blocks until released.
type stuck struct {
	*httptest.ResponseRecorder
	writing chan struct{}
	release chan struct{}
}

func (s *stuck) Write(b []byte) (int, error) {
	s.writing <- struct{}{}
	<-s.release
	return s.ResponseRecorder.Write(b)
}

// Publish does not wait for a stuck page, which later gets the latest stamp once.
func TestStuckPageHoldsNobodyUp(t *testing.T) {
	h := newHub(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest("GET", "/?topic=ann:1", nil).WithContext(ctx)
	req.Header.Set("X-Person", "ann")
	w := &stuck{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
	done := make(chan struct{})
	go func() { defer close(done); h.ServeHTTP(w, req) }()
	<-w.writing // "ready" is stuck
	for range 1000 {
		publish(t, h, "ann:1", "old")
	}
	publish(t, h, "ann:1", "new")
	w.release <- struct{}{}
	<-w.writing
	w.release <- struct{}{}
	select {
	case <-w.writing:
		t.Fatal("the burst was not folded")
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	<-done
	if body := w.Body.String(); strings.Count(body, "event: change") != 1 || !strings.Contains(body, `"stamp":"new"`) {
		t.Fatalf("stream %q", body)
	}
}

func TestPublishChecksItsArguments(t *testing.T) {
	h := newHub(t, nil)
	for _, topic := range []string{"", "a b", "a\nb", "é", strings.Repeat("a", 201)} {
		if err := h.Publish(context.Background(), topic, ""); !errors.Is(err, live.ErrTopic) {
			t.Errorf("topic %q: %v", topic, err)
		}
	}
	for _, stamp := range []string{"a b", strings.Repeat("a", 65)} {
		if err := h.Publish(context.Background(), "t", stamp); !errors.Is(err, live.ErrStamp) {
			t.Errorf("stamp %q: %v", stamp, err)
		}
	}
}

func TestNewHubChecksItsConfig(t *testing.T) {
	person, allow := func(*http.Request) string { return "" }, func(*http.Request, string) (bool, error) { return false, nil }
	for _, c := range []live.HubConfig{{}, {Person: person}, {Allow: allow}, {Person: person, Allow: allow, Heartbeat: time.Minute}} {
		if _, err := live.NewHub(c); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
}
