package feedback_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/feedback"
	"github.com/more-than-code/product-kit/server/feedback/feedbacktest"
	"github.com/more-than-code/product-kit/server/jsjson"
)

type memTx = *feedbacktest.MemTx

var now = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

type setup struct {
	dd     *feedbacktest.DD
	store  *feedbacktest.MemStore
	config feedback.Config[memTx]
	log    bytes.Buffer
}

// secretText stands for what a product's redaction removes.
const secretText = "me@example.com"

func newSetup(t *testing.T) *setup {
	s := &setup{dd: feedbacktest.NewDD(t), store: &feedbacktest.MemStore{}}
	s.config = feedback.Config[memTx]{
		Store:     s.store,
		Product:   "tutored",
		URL:       s.dd.URL + "/",
		Token:     func(context.Context) (string, string, error) { return s.dd.Token, "con_1", nil },
		Reporters: []string{"learner", "tester"},
		Sources:   map[string]string{"tutored-pip": "chat", "tutored-mcp": "mcp"},
		Area:      "learner-report",
		Redact:    func(s string) string { return strings.ReplaceAll(s, secretText, "[redacted-email]") },
		Log:       slog.New(slog.NewTextHandler(&s.log, nil)),
		Now:       func() time.Time { return now },
	}
	return s
}

func (s *setup) send(t *testing.T, from feedback.From, r feedback.Report) (feedback.Saved, error) {
	t.Helper()
	sender, err := feedback.New(s.config)
	if err != nil {
		t.Fatal(err)
	}
	return sender.Send(t.Context(), from, r)
}

func learner(user string) feedback.From {
	return feedback.From{UserID: user, Reporter: "learner", Source: "tutored-pip", DailyLimit: 10}
}

const reportID = "4b0d2c6e-8f1a-4e3b-9c5d-1a2b3c4d5e01"

func micReport() feedback.Report {
	return feedback.Report{
		ID: reportID,
		Draft: feedback.Draft{Kind: feedback.KindDefect, Title: "The mic stops after one word",
			Details: "In chat, the mic stops listening after the first word."},
		Client: feedback.ClientWeb, Route: "/chat", AppVersion: "0.4.4",
	}
}

func sameJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("%v: %s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// The two bodies are Tutored's own recordings (ttd-backend dev 7b6a300,
// contract/testdata/go/reports/dd_created.json and dd_idea.json) plus the reference, so adopting the
// package changes nothing else that Defect Drainer gets.
func TestSendsWhatTutoredSends(t *testing.T) {
	s := newSetup(t)
	serverErrors := []any{}
	s.config.Context = func(context.Context, memTx, string, feedback.Report) (*jsjson.Object, error) {
		return jsjson.NewObject("server_errors", serverErrors), nil
	}
	serverErrors = append(serverErrors, jsjson.NewObject("request_id", "req-contract-1", "route", "POST /api/chat",
		"status", 500.0, "message", "failed for [redacted-email]"))
	if _, err := s.send(t, learner("7"), micReport()); err != nil {
		t.Fatal(err)
	}
	serverErrors = []any{}
	tester := learner("8")
	tester.Reporter = "tester"
	idea := micReport()
	idea.ID, idea.Kind, idea.Title, idea.Client, idea.Route, idea.AppVersion = strings.ToUpper(reportID), feedback.KindRequirement, "Dark mode for drills", feedback.ClientIOS, "", ""
	if _, err := s.send(t, tester, idea); err != nil {
		t.Fatal(err)
	}

	posts := s.dd.Posts()
	if len(posts) != 2 {
		t.Fatalf("%d posts, want 2", len(posts))
	}
	sameJSON(t, posts[0].Body, `{"area":"learner-report","client":"web",
		"comment":"The mic stops after one word\n\nIn chat, the mic stops listening after the first word.",
		"context":{"app":{"platform":"web","version":"0.4.4"},"kind":"defect","server_errors":[
			{"message":"failed for [redacted-email]","request_id":"req-contract-1","route":"POST /api/chat","status":500}]},
		"kind":"defect","reference":"`+feedback.Reference("7", reportID)+`","reporter":"learner","severity":"P3","source":"tutored-pip","surface":"/chat"}`)
	sameJSON(t, posts[1].Body, `{"area":"learner-report","client":"ios",
		"comment":"Dark mode for drills\n\nIn chat, the mic stops listening after the first word.",
		"context":{"app":{"platform":"ios","version":null},"kind":"requirement","server_errors":[]},
		"kind":"requirement","reference":"`+feedback.Reference("8", reportID)+`","reporter":"tester","severity":"P3","source":"tutored-pip","surface":"chat"}`)
	if p := posts[0]; p.ContentType != "application/json" || p.Authorization != "Bearer "+s.dd.Token || p.Key != feedback.Key("tutored", "7", reportID) {
		t.Errorf("headers %+v", p)
	}
	if posts[1].Key != feedback.Key("tutored", "8", reportID) {
		t.Error("a report id in capitals makes another key")
	}
}

// pngFile is the smallest picture that shows a note was taken out.
const pngFile = "\x89PNG\r\n\x1a\n" + "\x00\x00\x00\x02IDATab1234" + "\x00\x00\x00\x00IEND\xaeB\x60\x82"

func TestSendsPictures(t *testing.T) {
	s := newSetup(t)
	sender, err := feedback.New(s.config)
	if err != nil {
		t.Fatal(err)
	}
	r := micReport()
	r.Details = "Line one.\r\n學 \"two\" " + secretText
	r.Kind = feedback.KindRequirement
	noted := strings.Replace(pngFile, "\x00\x00\x00\x02IDAT", "\x00\x00\x00\x02tEXtme1234\x00\x00\x00\x02IDAT", 1)
	files := [][]byte{[]byte(noted), []byte(pngFile), []byte(pngFile), []byte(pngFile)}
	first, err := sender.SendWithPictures(t.Context(), learner("7"), r, files)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := sender.SendWithPictures(t.Context(), learner("7"), r, files); err != nil || again != first {
		t.Errorf("again %+v, %v; want %+v", again, err, first)
	}
	other := micReport()
	if _, err := s.send(t, learner("8"), other); err != nil {
		t.Fatal(err)
	}

	posts := s.dd.Posts()
	if len(posts) != 2 {
		t.Fatalf("%d posts, want 2", len(posts))
	}
	p := posts[0]
	if p.Key != feedback.Key("tutored", "7", reportID) || p.Authorization != "Bearer "+s.dd.Token {
		t.Errorf("headers %q %q", p.Key, p.Authorization)
	}
	sameJSON(t, []byte(p.Fields["context"]), `{"app":{"platform":"web","version":"0.4.4"},"kind":"requirement"}`)
	delete(p.Fields, "context")
	if want := (map[string]string{
		"comment": "The mic stops after one word\n\nLine one.\r\n學 \"two\" [redacted-email]", "kind": "requirement", "severity": "P3",
		"client": "web", "surface": "/chat", "area": "learner-report", "source": "tutored-pip", "reporter": "learner",
		"reference": feedback.Reference("7", reportID),
	}); !reflect.DeepEqual(p.Fields, want) {
		t.Errorf("fields %v\nwant   %v", p.Fields, want)
	}
	if len(p.Pictures) != 4 {
		t.Fatalf("%d pictures, want 4", len(p.Pictures))
	}
	for i, got := range p.Pictures {
		if want := "picture-" + string(rune('1'+i)) + ".png"; got.Name != want || string(got.Data) != pngFile {
			t.Errorf("picture %d: %q %q", i+1, got.Name, got.Data)
		}
	}
	if posts[1].ContentType != "application/json" || posts[1].Pictures != nil {
		t.Errorf("a report without pictures went as %s", posts[1].ContentType)
	}
}

func TestRefusedPicturesFileNothing(t *testing.T) {
	s := newSetup(t)
	sender, err := feedback.New(s.config)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sender.SendWithPictures(t.Context(), learner("7"), micReport(), [][]byte{[]byte(pngFile), []byte("<svg/>")})
	if status, code, ok := feedback.Status(err); !ok || status != 400 || code != feedback.CodeInvalidPictures {
		t.Errorf("error %v", err)
	}
	if len(s.dd.Posts()) != 0 || len(s.store.Rows()) != 0 {
		t.Error("something was filed")
	}
}

func TestSentAgain(t *testing.T) {
	s := newSetup(t)
	first, err := s.send(t, learner("7"), micReport())
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.send(t, learner("7"), micReport())
	if err != nil || again != first {
		t.Errorf("again %+v, %v; want %+v", again, err, first)
	}
	other, err := s.send(t, learner("8"), micReport())
	if err != nil || other.ItemID == first.ItemID {
		t.Errorf("another user with the same report id got %+v, %v", other, err)
	}
	if n := len(s.store.Rows()); n != 2 {
		t.Errorf("%d rows, want 2", n)
	}
}

// A stored report sent again is answered from the table: no push, no limit, no connection needed.
func TestSentAgainIsNotRefused(t *testing.T) {
	s := newSetup(t)
	from := learner("7")
	from.DailyLimit = 1
	first, err := s.send(t, from, micReport())
	if err != nil {
		t.Fatal(err)
	}
	s.config.Token = func(context.Context) (string, string, error) { return "", "", nil }
	if again, err := s.send(t, from, micReport()); err != nil || again != first {
		t.Errorf("again %+v, %v; want %+v", again, err, first)
	}
	if n := len(s.dd.Posts()); n != 1 {
		t.Errorf("%d posts, want 1", n)
	}
}

// Closing the connection during the push must not file a report that nothing counts.
func TestPersonGone(t *testing.T) {
	s := newSetup(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.dd.Answer(func(w http.ResponseWriter, _ *http.Request) {
		cancel()
		time.Sleep(20 * time.Millisecond) // the client would give up here
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"job":{"defectId":"DEF-1"}}`)
	})
	sender, err := feedback.New(s.config)
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := sender.Send(ctx, learner("7"), micReport()); err != nil || saved.ItemID != "DEF-1" {
		t.Errorf("got %+v, %v", saved, err)
	}
	if n := len(s.store.Rows()); n != 1 {
		t.Errorf("%d rows, want 1", n)
	}
}

// slowStore holds the user's lock until little time is left.
type slowStore struct {
	*feedbacktest.MemStore
	wait time.Duration
}

func (s slowStore) Locked(ctx context.Context, userID string, fn func(context.Context, memTx) error) error {
	return s.MemStore.Locked(ctx, userID, func(ctx context.Context, tx memTx) error {
		time.Sleep(s.wait)
		return fn(ctx, tx)
	})
}

func TestNotSentWithoutTimeToStoreIt(t *testing.T) {
	s := newSetup(t)
	s.config.Timeout = 50 * time.Millisecond
	s.config.Store = slowStore{s.store, 60 * time.Millisecond}
	if _, err := s.send(t, learner("7"), micReport()); !errors.Is(err, feedback.ErrNotSent) || len(s.dd.Posts()) != 0 {
		t.Errorf("error %v, %d posts", err, len(s.dd.Posts()))
	}
	if !strings.Contains(s.log.String(), "not pushed") {
		t.Errorf("log %q", s.log.String())
	}
}

func TestRouteWithoutQuery(t *testing.T) {
	for route, want := range map[string]string{
		"/reset?token=s3cret": "/reset", "/callback#access=s3cret": "/callback", "?code=s3cret": "chat", "/chat": "/chat",
	} {
		s := newSetup(t)
		r := micReport()
		r.Route = route
		if _, err := s.send(t, learner("7"), r); err != nil {
			t.Fatal(err)
		}
		body := string(s.dd.Posts()[0].Body)
		if !strings.Contains(body, `"surface":"`+want+`"`) || strings.Contains(body+s.store.Rows()[0].Report.Route, "s3cret") {
			t.Errorf("%s: sent %s", route, body)
		}
	}
}

func TestNoPersonLeavesTheProduct(t *testing.T) {
	s := newSetup(t)
	const user = "usr_41ce7fa0"
	r := micReport()
	r.Title, r.Details = "Mail to "+secretText, "I am "+secretText
	r.Route, r.AppVersion = "/u/"+secretText, secretText
	if _, err := s.send(t, learner(user), r); err != nil {
		t.Fatal(err)
	}
	post := s.dd.Posts()[0]
	for _, part := range []string{string(post.Body), post.Key} {
		if strings.Contains(part, user) || strings.Contains(part, secretText) {
			t.Errorf("sent %s", part)
		}
	}
	if !regexp.MustCompile(`^tutored:[0-9a-f]{64}$`).MatchString(post.Key) {
		t.Errorf("key %q", post.Key)
	}
	row := s.store.Rows()[0]
	if row.UserID != user || strings.Contains(row.Report.Title+row.Report.Details+row.Report.Route+row.Report.AppVersion, secretText) {
		t.Errorf("stored %+v", row)
	}
}

func TestReporterIsADeclaredRole(t *testing.T) {
	s := newSetup(t)
	for name, change := range map[string]func(*feedback.From){
		"a code in the reporter": func(f *feedback.From) { f.Reporter = "learner 7f3a" },
		"no reporter":            func(f *feedback.From) { f.Reporter = "" },
		"an undeclared source":   func(f *feedback.From) { f.Source = "tutored-7f3a" },
		"no user":                func(f *feedback.From) { f.UserID = "" },
	} {
		from := learner("7")
		change(&from)
		_, err := s.send(t, from, micReport())
		if err == nil || strings.Contains(err.Error(), "7f3a") {
			t.Errorf("%s: error %v", name, err)
		}
		if _, _, ok := feedback.Status(err); ok {
			t.Errorf("%s: read as the person's mistake", name)
		}
	}
	for _, key := range []string{"user", "app", "kind", "User"} {
		s.config.Context = func(context.Context, memTx, string, feedback.Report) (*jsjson.Object, error) {
			return jsjson.NewObject(key, "7f3a"), nil
		}
		if _, err := s.send(t, learner("7"), micReport()); err == nil {
			t.Errorf("Context may set %q", key)
		}
	}
	if n := len(s.dd.Posts()); n != 0 {
		t.Errorf("%d reports left", n)
	}
}

func TestLimits(t *testing.T) {
	s := newSetup(t)
	s.config.ProductLimit = 3
	from := learner("7")
	from.DailyLimit = 2
	send := func(from feedback.From, last string) error {
		r := micReport()
		r.ID = reportID[:35] + last
		_, err := s.send(t, from, r)
		return err
	}
	for _, last := range []string{"1", "2"} {
		if err := send(from, last); err != nil {
			t.Fatal(err)
		}
	}
	if err := send(from, "3"); !errors.Is(err, feedback.ErrDailyLimit) {
		t.Errorf("a third report: %v", err)
	}
	mcp := from
	mcp.Source = "tutored-mcp"
	if err := send(mcp, "3"); !errors.Is(err, feedback.ErrDailyLimit) {
		t.Errorf("the other source has its own limit: %v", err)
	}
	if err := send(feedback.From{UserID: "8", Reporter: "learner", Source: "tutored-pip"}, "1"); !errors.Is(err, feedback.ErrDailyLimit) {
		t.Errorf("no limit given: %v", err)
	}
	if err := send(learner("8"), "1"); err != nil {
		t.Fatal(err)
	}
	if err := send(learner("9"), "1"); !errors.Is(err, feedback.ErrProductLimit) {
		t.Errorf("a fourth report of the product: %v", err)
	}
	if n := len(s.dd.Posts()); n != 3 {
		t.Errorf("%d posts, want 3", n)
	}
	s.config.Now = func() time.Time { return now.Add(24*time.Hour + time.Microsecond) }
	if err := send(from, "3"); err != nil {
		t.Errorf("a day later: %v", err)
	}
}

func TestNotSent(t *testing.T) {
	filed := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "/api/intake/json")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}
	}
	const good = `{"job":{"defectId":"DEF-1"}}`
	for name, answer := range map[string]http.HandlerFunc{
		"400":           filed(400, `{"error":"invalid_intake"}`),
		"409":           filed(409, `{"error":"intake_in_progress"}`),
		"429":           filed(429, ""),
		"500":           filed(500, good),
		"redirect":      filed(307, good),
		"201":           filed(201, good),
		"no JSON":       filed(202, "ok"),
		"no item":       filed(202, `{"job":{}}`),
		"a strange id":  filed(202, `{"job":{"defectId":"<b>DEF-1</b>"}}`),
		"no connection": func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"too slow":      func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() },
	} {
		t.Run(name, func(t *testing.T) {
			s := newSetup(t)
			if name == "too slow" {
				s.config.Timeout = 50 * time.Millisecond
			}
			s.dd.Answer(answer)
			s.config.Ended = func(context.Context, string) { t.Error("the connection ended") }
			if _, err := s.send(t, learner("7"), micReport()); !errors.Is(err, feedback.ErrNotSent) {
				t.Fatalf("error %v", err)
			}
			if len(s.store.Rows()) != 0 {
				t.Error("a report that was not sent is stored")
			}
			if n := len(s.dd.Posts()); n != 1 {
				t.Errorf("%d posts, want 1", n)
			}
			for _, leak := range []string{s.dd.Token, "mic", s.dd.URL, `"7"`} {
				if strings.Contains(s.log.String(), leak) {
					t.Errorf("the log says %q: %s", leak, s.log.String())
				}
			}
			s.dd.Answer(nil)
			s.config.Timeout = 0
			if _, err := s.send(t, learner("7"), micReport()); err != nil {
				t.Errorf("sent again: %v", err)
			}
		})
	}
}

func TestConnection(t *testing.T) {
	s := newSetup(t)
	token := ""
	var ended []string
	s.config.Token = func(context.Context) (string, string, error) { return token, "con_1", nil }
	s.config.Ended = func(ctx context.Context, id string) {
		if ctx.Err() != nil {
			t.Error("Ended got a finished context")
		}
		ended = append(ended, id)
	}
	if _, err := s.send(t, learner("7"), micReport()); !errors.Is(err, feedback.ErrUnavailable) || len(s.dd.Posts()) != 0 {
		t.Errorf("not connected: %v", err)
	}
	if ended != nil {
		t.Error("Ended ran without a token")
	}
	token = "dd_ing_revoked"
	if _, err := s.send(t, learner("7"), micReport()); !errors.Is(err, feedback.ErrUnavailable) {
		t.Errorf("revoked: %v", err)
	}
	if !reflect.DeepEqual(ended, []string{"con_1"}) || len(s.store.Rows()) != 0 {
		t.Errorf("ended %v, %d rows", ended, len(s.store.Rows()))
	}
	broken := errors.New("no database")
	s.config.Token = func(context.Context) (string, string, error) { return "", "", broken }
	if _, err := s.send(t, learner("7"), micReport()); !errors.Is(err, broken) {
		t.Errorf("Token failed: %v", err)
	}
}

func TestNew(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*feedback.Config[memTx])
		ok     bool
	}{
		"as it is":           {func(*feedback.Config[memTx]) {}, true},
		"https":              {func(c *feedback.Config[memTx]) { c.URL = "https://dd.example" }, true},
		"IPv6 loopback":      {func(c *feedback.Config[memTx]) { c.URL = "http://[::1]:8799" }, true},
		"remote http":        {func(c *feedback.Config[memTx]) { c.URL = "http://dd.example" }, false},
		"no scheme":          {func(c *feedback.Config[memTx]) { c.URL = "dd.example" }, false},
		"no URL":             {func(c *feedback.Config[memTx]) { c.URL = "" }, false},
		"a path":             {func(c *feedback.Config[memTx]) { c.URL = "https://dd.example/api" }, false},
		"a password":         {func(c *feedback.Config[memTx]) { c.URL = "https://a:b@dd.example" }, false},
		"no store":           {func(c *feedback.Config[memTx]) { c.Store = nil }, false},
		"no token":           {func(c *feedback.Config[memTx]) { c.Token = nil }, false},
		"no redaction":       {func(c *feedback.Config[memTx]) { c.Redact = nil }, false},
		"no area":            {func(c *feedback.Config[memTx]) { c.Area = "" }, false},
		"no product":         {func(c *feedback.Config[memTx]) { c.Product = "" }, false},
		"no reporters":       {func(c *feedback.Config[memTx]) { c.Reporters = nil }, false},
		"a code as reporter": {func(c *feedback.Config[memTx]) { c.Reporters = []string{"learner 7f3a"} }, false},
		"no sources":         {func(c *feedback.Config[memTx]) { c.Sources = nil }, false},
		"no surface":         {func(c *feedback.Config[memTx]) { c.Sources = map[string]string{"x": ""} }, false},
	} {
		s := newSetup(t)
		c.change(&s.config)
		if _, err := feedback.New(s.config); (err == nil) != c.ok {
			t.Errorf("%s: error %v", name, err)
		}
	}
}

// Each report has a code of its own that stays the same when it is sent again, is stored with the
// report, and holds neither id.
func TestReference(t *testing.T) {
	form := regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}$`)
	seen := map[string]bool{}
	for user := range 40 {
		for report := range 25 {
			code := feedback.Reference(fmt.Sprint(user), fmt.Sprintf("4b0d2c6e-8f1a-4e3b-9c5d-%012x", report))
			if !form.MatchString(code) {
				t.Fatalf("reference %q", code)
			}
			seen[code] = true
		}
	}
	if len(seen) != 1000 {
		t.Errorf("%d codes for 1000 reports", len(seen))
	}
	// Fixed: a product looks up codes it stored long ago.
	const want = "Q2TG-BMD8"
	if got := feedback.Reference("7", reportID); got != want {
		t.Errorf("Reference = %q, want %q", got, want)
	}

	s := newSetup(t)
	s.dd.Answer(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	if _, err := s.send(t, learner("7"), micReport()); !errors.Is(err, feedback.ErrNotSent) {
		t.Fatal(err)
	}
	s.dd.Answer(nil)
	again := micReport()
	again.ID = strings.ToUpper(reportID)
	if _, err := s.send(t, learner("7"), again); err != nil {
		t.Fatal(err)
	}
	for _, p := range s.dd.Posts() {
		var sent struct{ Reference string }
		if err := json.Unmarshal(p.Body, &sent); err != nil || sent.Reference != want {
			t.Errorf("sent reference %q, %v, want %q", sent.Reference, err, want)
		}
	}
	if rows := s.store.Rows(); len(rows) != 1 || rows[0].Reference != want {
		t.Errorf("stored %+v, want the reference %q", rows, want)
	}
}
