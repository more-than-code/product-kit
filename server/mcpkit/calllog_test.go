package mcpkit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu    sync.Mutex
	calls []Call
}

func (r *recorder) log(c Call) { r.mu.Lock(); r.calls = append(r.calls, c); r.mu.Unlock() }

func (r *recorder) all() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Call(nil), r.calls...)
}

func fastSlowCalls(t *testing.T) {
	old := slowCallAfter
	slowCallAfter = 20 * time.Millisecond
	t.Cleanup(func() { slowCallAfter = old })
}

// A call still running past slowCallAfter logs a Slow record naming it, and a
// call whose client went away ends cancelled.
func TestCallLogSlowAndCancelled(t *testing.T) {
	fastSlowCalls(t)
	var rec recorder
	ctx, cancel := context.WithCancel(context.Background())
	h := withCallLog(rec.log, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cl := callLogFrom(r.Context())
		cl.set(func(l *callLog) { l.method, l.tool, l.user, l.client = "tools/call", "submit_fix", "usr_1", "cli_1" })
		buf := make([]byte, 16)
		_, _ = r.Body.Read(buf)
		time.Sleep(60 * time.Millisecond)
		cancel()
		<-r.Context().Done()
	}))
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"x":1}`)).WithContext(ctx)
	h.ServeHTTP(httptest.NewRecorder(), r)

	calls := rec.all()
	if len(calls) != 2 {
		t.Fatalf("calls = %+v", calls)
	}
	s, c := calls[0], calls[1]
	if !s.Slow || s.Method != "tools/call" || s.Tool != "submit_fix" || s.Outcome != "" || s.Status != 0 ||
		s.RequestBytes != 7 || s.UserID != "usr_1" || s.ClientID != "cli_1" || s.Duration < 20*time.Millisecond {
		t.Errorf("slow record = %+v", s)
	}
	if c.Slow || c.Method != "tools/call" || c.Tool != "submit_fix" || c.Outcome != "cancelled" || c.Status != 200 ||
		c.RequestBytes != 7 || c.ResponseBytes != 0 || c.UserID != "usr_1" || c.ClientID != "cli_1" {
		t.Errorf("record = %+v", c)
	}
}

// subscriptions/listen is held open by the client on purpose: no Slow record,
// and the client closing it is stream_closed, not cancelled.
func TestCallLogListenStream(t *testing.T) {
	fastSlowCalls(t)
	var rec recorder
	ctx, cancel := context.WithCancel(context.Background())
	h := withCallLog(rec.log, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cl := callLogFrom(r.Context())
		cl.set(func(l *callLog) { l.method = listenMethod })
		time.Sleep(60 * time.Millisecond)
		cancel()
		<-r.Context().Done()
		cl.set(func(l *callLog) { l.outcome = "cancelled" })
	}))
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{}`)).WithContext(ctx)
	h.ServeHTTP(httptest.NewRecorder(), r)

	calls := rec.all()
	if len(calls) != 1 || calls[0].Method != listenMethod || calls[0].Tool != "-" || calls[0].Outcome != "stream_closed" {
		t.Fatalf("calls = %+v", calls)
	}
}

// A request refused before any method ran is outcome "-", with the status and
// the bytes written.
func TestCallLogRefused(t *testing.T) {
	var rec recorder
	h := withCallLog(rec.log, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad", http.StatusBadRequest)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/mcp", strings.NewReader(``)))
	calls := rec.all()
	if len(calls) != 1 || calls[0].Outcome != "-" || calls[0].Status != 400 || calls[0].ResponseBytes != 4 ||
		calls[0].Method != "-" || calls[0].UserID != "-" {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestLogName(t *testing.T) {
	for in, want := range map[string]string{
		"": "-", "get_defect": "get_defect", "tools/call": "tools/call", "a.b-c": "a.b-c",
		"a b": "?", "x\ny": "?", "é": "?", strings.Repeat("a", 64): strings.Repeat("a", 64), strings.Repeat("a", 65): "?",
	} {
		if got := logName(in); got != want {
			t.Errorf("logName(%q) = %q, want %q", in, got, want)
		}
	}
}
