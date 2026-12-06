package mcpkit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Call is one /mcp request's log record. It never holds arguments, results or
// headers. Each product formats it into its own log line.
type Call struct {
	// Method and Tool are the JSON-RPC method and, for tools/call, the tool
	// name: "-" when empty, "?" when not [A-Za-z0-9_/.-]{1,64}, so a client
	// cannot put arbitrary text in the log.
	Method, Tool string
	// Outcome is ok, tool_error (the tool answered isError), error (a Go
	// error), error:<code> (a JSON-RPC error), cancelled (the client went
	// away), stream_closed (the client closed a subscriptions/listen stream)
	// or - (refused before any method ran). Empty on a Slow record.
	Outcome string
	// Status is the HTTP status; 0 on a Slow record.
	Status        int
	Duration      time.Duration
	RequestBytes  int64
	ResponseBytes int64 // 0 on a Slow record
	// UserID and ClientID come from Bind, sanitised like Method.
	UserID, ClientID string
	// Slow marks a warning that the call is still running after 90 seconds
	// (ahead of a 100 s edge timeout), so a call that never returns still
	// names itself. The request's own record follows when it ends.
	// subscriptions/listen, held open on purpose, never gets one.
	Slow bool
}

// slowCallAfter is when a call still running logs a Slow record. A var for
// tests.
var slowCallAfter = 90 * time.Second

// listenMethod is SEP-2575's subscriptions/listen: a stream the client holds
// open on purpose and closes itself, so it is never a slow call.
const listenMethod = "subscriptions/listen"

var safeName = regexp.MustCompile(`^[A-Za-z0-9_/.-]{1,64}$`)

func logName(s string) string {
	if s == "" {
		return "-"
	}
	if !safeName.MatchString(s) {
		return "?"
	}
	return s
}

// callLog is one request's record while it runs. The HTTP wrapper owns it;
// the SDK middleware fills in the method, tool and outcome, and NewHandler
// the caller.
type callLog struct {
	mu      sync.Mutex
	method  string
	tool    string
	outcome string
	user    string
	client  string
}

func (l *callLog) set(f func(*callLog)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f(l)
}

func (l *callLog) names() (method, tool, outcome, user, client string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return logName(l.method), logName(l.tool), l.outcome, logName(l.user), logName(l.client)
}

type callLogKey struct{}

func callLogFrom(ctx context.Context) *callLog {
	l, _ := ctx.Value(callLogKey{}).(*callLog)
	return l
}

// withCallLog hands log one Call per request, and a Slow one when a call
// other than subscriptions/listen is still running after slowCallAfter.
func withCallLog(log func(Call), next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		cl := &callLog{}
		body := &countingBody{ReadCloser: r.Body}
		r.Body = body
		r = r.WithContext(context.WithValue(r.Context(), callLogKey{}, cl))
		cw := &countingWriter{ResponseWriter: w}
		slow := time.AfterFunc(slowCallAfter, func() {
			m, t, _, u, c := cl.names()
			if m == listenMethod {
				return
			}
			log(Call{Method: m, Tool: t, Duration: time.Since(start), RequestBytes: body.n.Load(), UserID: u, ClientID: c, Slow: true})
		})
		defer slow.Stop()
		next.ServeHTTP(cw, r)
		m, t, o, u, c := cl.names()
		if o == "" {
			o = "-"
		}
		if r.Context().Err() != nil {
			o = "cancelled"
		}
		if m == listenMethod && o == "cancelled" {
			o = "stream_closed"
		}
		status := cw.status
		if status == 0 {
			status = http.StatusOK
		}
		log(Call{Method: m, Tool: t, Outcome: o, Status: status, Duration: time.Since(start),
			RequestBytes: body.n.Load(), ResponseBytes: cw.n, UserID: u, ClientID: c})
	})
}

// logMiddleware records the method, the tool name of a tools/call, and the
// outcome.
func logMiddleware(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		cl := callLogFrom(ctx)
		if cl == nil {
			return next(ctx, method, req)
		}
		tool := ""
		if p, ok := req.GetParams().(*sdk.CallToolParamsRaw); ok && p != nil {
			tool = p.Name
		}
		cl.set(func(l *callLog) { l.method, l.tool = method, tool })
		res, err := next(ctx, method, req)
		outcome := "ok"
		var we *jsonrpc.Error
		switch {
		case ctx.Err() != nil:
			outcome = "cancelled"
		case errors.As(err, &we):
			outcome = fmt.Sprintf("error:%d", we.Code)
		case err != nil:
			outcome = "error"
		default:
			if tr, ok := res.(*sdk.CallToolResult); ok && tr != nil && tr.IsError {
				outcome = "tool_error"
			}
		}
		cl.set(func(l *callLog) { l.outcome = outcome })
		return res, err
	}
}

// countingBody counts the request bytes the SDK read.
type countingBody struct {
	io.ReadCloser
	n atomic.Int64 // read by the slow-call timer too
}

func (b *countingBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.n.Add(int64(n))
	return n, err
}

// countingWriter records the status and counts the response bytes.
type countingWriter struct {
	http.ResponseWriter
	status int
	n      int64
}

func (w *countingWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *countingWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.n += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *countingWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *countingWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
