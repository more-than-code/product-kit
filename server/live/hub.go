package live

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/httpx"
)

const (
	defaultMaxStreams = 20
	defaultHeartbeat  = 25 * time.Second
	defaultMaxAge     = 10 * time.Minute
	maxTopics         = 50
	writeWait         = 10 * time.Second
)

// HubConfig is what a product decides. Person and Allow are required.
type HubConfig struct {
	// Person returns the id of the signed-in person, "" when nobody is (401).
	Person func(r *http.Request) string
	// Allow says whether the person behind r may listen to topic. Check it as the topic's own read
	// route would. A refused topic is left out of the stream; the others still work.
	Allow func(r *http.Request, topic string) (bool, error)
	// MaxStreams is how many streams one person may hold open; default 20. Only visible tabs hold
	// one.
	MaxStreams int
	// MaxAge ends a stream so that the page connects again and Person and Allow are asked again:
	// the longest a signed-out or removed person still hears signals. Default 10 minutes.
	MaxAge time.Duration
	// Heartbeat keeps proxies from closing a quiet stream and shows the page that the stream is
	// alive; default 25 s, at most 30 s because the page gives up on a stream silent for 60.
	Heartbeat time.Duration
}

// Hub is a Publisher that holds the pages' streams in this process. It reaches only pages
// connected to this process, so it is for a product that one process serves. It is safe for
// concurrent use.
//
// Mount it on a GET route behind the product's sign-in, such as "GET /api/live":
// GET ?topic=a&topic=b answers a text/event-stream. Call Close when the server shuts down
// (http.Server.RegisterOnShutdown), or Shutdown waits for every open page.
type Hub struct {
	c      HubConfig
	closed chan struct{}
	once   sync.Once

	mu      sync.Mutex
	topics  map[string]map[*stream]struct{}
	persons map[string]int
}

// stream is one open page. Signals wait in pending, one per topic, so a slow page never holds a
// Publish up and never takes more memory than its topics.
type stream struct {
	wake    chan struct{}
	pending map[string]string // topic to its latest stamp; guarded by Hub.mu
}

// NewHub checks c, so a mistake stops the server at start.
func NewHub(c HubConfig) (*Hub, error) {
	if c.Person == nil || c.Allow == nil {
		return nil, errors.New("live: Person and Allow are required")
	}
	if c.MaxStreams <= 0 {
		c.MaxStreams = defaultMaxStreams
	}
	if c.MaxAge <= 0 {
		c.MaxAge = defaultMaxAge
	}
	if c.Heartbeat <= 0 {
		c.Heartbeat = defaultHeartbeat
	}
	if c.Heartbeat > 30*time.Second {
		return nil, errors.New("live: Heartbeat must be at most 30 seconds")
	}
	return &Hub{
		c:       c,
		closed:  make(chan struct{}),
		topics:  map[string]map[*stream]struct{}{},
		persons: map[string]int{},
	}, nil
}

// Close ends every stream and refuses new ones.
func (h *Hub) Close() { h.once.Do(func() { close(h.closed) }) }

// Publish implements Publisher. It never waits for a page.
func (h *Hub) Publish(_ context.Context, topic, stamp string) error {
	if err := check(topic, stamp); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.topics[topic] {
		s.pending[topic] = stamp
		select {
		case s.wake <- struct{}{}:
		default: // already told to look
		}
	}
	return nil
}

func (h *Hub) isClosed() bool {
	select {
	case <-h.closed:
		return true
	default:
		return false
	}
}

// ServeHTTP answers one page's stream.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Another site's page could not read the stream, but it would take one of the person's.
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		httpx.WriteError(w, http.StatusForbidden, "forbidden", nil)
		return
	}
	person := h.c.Person(r)
	if person == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", nil)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	topics := slices.Clone(r.URL.Query()["topic"])
	slices.Sort(topics)
	topics = slices.Compact(topics)
	if len(topics) == 0 || len(topics) > maxTopics || slices.ContainsFunc(topics, func(t string) bool { return check(t, "") != nil }) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_input", nil)
		return
	}
	if h.isClosed() {
		httpx.WriteError(w, http.StatusServiceUnavailable, "unavailable", nil)
		return
	}
	// Counted before Allow, which may read the database.
	if !h.enter(person) {
		httpx.WriteError(w, http.StatusTooManyRequests, "rate_limited", nil)
		return
	}
	defer h.leave(person)

	allowed := make([]string, 0, len(topics))
	for _, t := range topics {
		ok, err := h.c.Allow(r, t)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "internal", nil)
			return
		}
		if ok {
			allowed = append(allowed, t)
		}
	}
	// The same answer for a topic that does not exist and one that is not the person's.
	if len(allowed) == 0 {
		httpx.WriteError(w, http.StatusNotFound, "not_found", nil)
		return
	}

	// Listening starts before the page hears "ready", on which it reads: no change falls between.
	s := h.join(allowed)
	defer h.part(s, allowed)
	h.run(w, r, s, allowed)
}

// run writes the stream until the page goes away, MaxAge passes or the Hub closes.
func (h *Hub) run(w http.ResponseWriter, r *http.Request, s *stream, allowed []string) {
	rc := http.NewResponseController(w)
	// The connection may serve another request after a stream that ended by itself.
	defer func() { _ = rc.SetWriteDeadline(time.Time{}) }()
	send := func(event string, data any) bool {
		body, err := json.Marshal(data)
		if err != nil {
			return false
		}
		// Each write gets its own deadline: the server's WriteTimeout would end the stream, and
		// without one a page that stopped reading would hold it for ever. A writer that has no
		// deadlines keeps the server's.
		_ = rc.SetWriteDeadline(time.Now().Add(writeWait))
		if _, err := w.Write([]byte("event: " + event + "\ndata: " + string(body) + "\n\n")); err != nil {
			return false
		}
		return rc.Flush() == nil
	}

	head := w.Header()
	head.Set("Content-Type", "text/event-stream")
	head.Set("Cache-Control", "no-store")
	head.Set("X-Accel-Buffering", "no") // nginx would hold the signals back
	if !send("ready", map[string][]string{"topics": allowed}) {
		return
	}

	beat := time.NewTicker(h.c.Heartbeat)
	defer beat.Stop()
	end := time.NewTimer(h.c.MaxAge)
	defer end.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-h.closed:
			return
		case <-end.C:
			return
		case <-beat.C:
			if !send("ping", struct{}{}) {
				return
			}
		case <-s.wake:
			for topic, stamp := range h.take(s) {
				if !send("change", map[string]string{"topic": topic, "stamp": stamp}) {
					return
				}
			}
		}
	}
}

func (h *Hub) enter(person string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.persons[person] >= h.c.MaxStreams {
		return false
	}
	h.persons[person]++
	return true
}

func (h *Hub) leave(person string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.persons[person]--; h.persons[person] <= 0 {
		delete(h.persons, person)
	}
}

func (h *Hub) join(topics []string) *stream {
	s := &stream{wake: make(chan struct{}, 1), pending: map[string]string{}}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, t := range topics {
		if h.topics[t] == nil {
			h.topics[t] = map[*stream]struct{}{}
		}
		h.topics[t][s] = struct{}{}
	}
	return s
}

func (h *Hub) part(s *stream, topics []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, t := range topics {
		delete(h.topics[t], s)
		if len(h.topics[t]) == 0 {
			delete(h.topics, t)
		}
	}
}

func (h *Hub) take(s *stream) map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	taken := s.pending
	s.pending = map[string]string{}
	return taken
}
