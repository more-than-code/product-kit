package comments_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/comments"
	"github.com/more-than-code/product-kit/server/comments/commentstest"
	"github.com/more-than-code/product-kit/server/toolparity"
)

type mem = commentstest.Mem

var (
	pack   = comments.Record{Kind: "pack", ID: "p1"}
	both   = []string{"team", "client"}
	joe    = comments.Caller{Author: comments.Author{UserID: "joe"}, Audiences: both}
	mira   = comments.Caller{Author: comments.Author{UserID: "mira"}, Audiences: []string{"client"}}
	claude = comments.Caller{Author: comments.Author{UserID: "joe", ClientID: "c1", Client: "Claude"}, Audiences: both}
	other  = comments.Caller{Author: comments.Author{UserID: "joe", ClientID: "c2", Client: "Other"}, Audiences: both}
)

type fixture struct {
	*comments.Service[*mem]
	t      *testing.T
	db     *mem
	events []string
	fail   error
}

func setup(t *testing.T) *fixture {
	f := &fixture{t: t, db: &mem{}}
	at := time.Date(2026, 1, 2, 3, 4, 5, 1234, time.UTC)
	f.Service = &comments.Service[*mem]{
		Store: commentstest.MemStore{},
		Now:   func() time.Time { at = at.Add(time.Second); return at },
		OnEvent: func(_ context.Context, db *mem, e comments.Event) error {
			f.events = append(f.events, fmt.Sprintf("%s by %s%s", e.Kind, e.By.UserID, e.By.Client))
			return f.fail
		},
	}
	return f
}

func on(audience, text string) comments.Start {
	return comments.Start{Record: pack, Audience: audience, Text: text}
}

func (f *fixture) start(c comments.Caller, audience, text string) comments.Thread {
	f.t.Helper()
	th, err := f.Start(f.t.Context(), f.db, c, on(audience, text))
	if err != nil {
		f.t.Fatalf("Start: %v", err)
	}
	return th
}

func wantCode(t *testing.T, what string, err error, status int, code string) {
	t.Helper()
	if s, c, _ := comments.Status(fmt.Errorf("wrapped: %w", err)); err == nil || s != status || c != code {
		t.Errorf("%s = %v (%d %s), want %d %s", what, err, s, c, status, code)
	}
}

func TestStart(t *testing.T) {
	f := setup(t)
	th, err := f.Start(t.Context(), f.db, claude, comments.Start{
		Record: pack, Anchor: "scenes/2", Version: 3, Quote: " Kia ora ", Audience: "client", Text: " Shorter?\r\nIt is long. ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if th.Quote != "Kia ora" || th.Comments[0].Text != "Shorter?\nIt is long." || th.Comments[0].Author != claude.Author || th.Closed != nil {
		t.Errorf("Start = %+v", th)
	}
	if got, err := f.Get(t.Context(), f.db, mira, pack, th.ID); err != nil || got.Anchor != "scenes/2" || got.Version != 3 {
		t.Errorf("Get = %+v, %v", got, err)
	}
	if fmt.Sprint(f.events) != "[started by joeClaude]" {
		t.Errorf("events = %v", f.events)
	}
}

func TestStartRefuses(t *testing.T) {
	f := setup(t)
	for name, c := range map[string]struct {
		change func(*comments.Start)
		code   string
	}{
		"no text":            {func(n *comments.Start) { n.Text = " \n " }, "invalid_comment"},
		"long text":          {func(n *comments.Start) { n.Text = strings.Repeat("é", 4001) }, "invalid_comment"},
		"a zero byte":        {func(n *comments.Start) { n.Text = "a\x00b" }, "invalid_comment"},
		"broken text":        {func(n *comments.Start) { n.Text = "a\xff" }, "invalid_comment"},
		"long quote":         {func(n *comments.Start) { n.Quote = strings.Repeat("é", 501) }, "invalid_quote"},
		"long anchor":        {func(n *comments.Start) { n.Anchor = strings.Repeat("a", 301) }, "invalid_anchor"},
		"two line anchor":    {func(n *comments.Start) { n.Anchor = "a\nb" }, "invalid_anchor"},
		"negative version":   {func(n *comments.Start) { n.Version = -1 }, "invalid_anchor"},
		"huge version":       {func(n *comments.Start) { n.Version = 1 << 40 }, "invalid_anchor"},
		"not their audience": {func(n *comments.Start) { n.Audience = "team" }, "invalid_audience"},
		"no such audience":   {func(n *comments.Start) { n.Audience = "" }, "invalid_audience"},
	} {
		n := on("client", "ok")
		c.change(&n)
		_, err := f.Start(t.Context(), f.db, mira, n)
		wantCode(t, name, err, 400, c.code)
	}
	for _, c := range []comments.Caller{{Author: joe.Author}, {Audiences: both}} {
		if _, err := f.Start(t.Context(), f.db, c, on("client", "ok")); err == nil {
			t.Errorf("Start by %+v = nil, want an error", c)
		}
	}
	if len(f.events) != 0 {
		t.Errorf("events of refused comments = %v", f.events)
	}
	f.start(mira, "client", strings.Repeat("é", 4000))
}

func TestAnswerComesAfterWhatItAnswers(t *testing.T) {
	f := setup(t)
	th := f.start(claude, "team", "first")
	f.Now = func() time.Time { return th.Comments[0].At.Add(-time.Minute) } // another server
	if _, err := f.Answer(t.Context(), f.db, joe, pack, th.ID, "second"); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.Get(t.Context(), f.db, joe, pack, th.ID); got.Comments[0].Text != "first" {
		t.Errorf("the thread begins with %q", got.Comments[0].Text)
	}
}

func TestAnswer(t *testing.T) {
	f := setup(t)
	th := f.start(joe, "client", "first")
	got, err := f.Answer(t.Context(), f.db, mira, pack, th.ID, "second")
	if err != nil || len(got.Comments) != 2 {
		t.Fatalf("Answer = %+v, %v", got, err)
	}
	if fmt.Sprint(f.events) != "[started by joe answered by mira]" {
		t.Errorf("events = %v", f.events)
	}
	if _, err := f.Close(t.Context(), f.db, mira, pack, th.ID); err != nil {
		t.Fatal(err)
	}
	_, err = f.Answer(t.Context(), f.db, joe, pack, th.ID, "late")
	wantCode(t, "an answer to a closed thread", err, 409, "thread_closed")
	for range comments.MaxComments - 1 {
		if th.Comments[0].Text == "first" {
			th = f.start(joe, "team", "full")
			continue
		}
		if _, err := f.Answer(t.Context(), f.db, joe, pack, th.ID, "more"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.Answer(t.Context(), f.db, joe, pack, th.ID, "the 200th"); err != nil {
		t.Fatal(err)
	}
	_, err = f.Answer(t.Context(), f.db, joe, pack, th.ID, "the 201st")
	wantCode(t, "one answer too many", err, 409, "thread_full")
}

// Every call on a thread of an audience the caller may not see, or of another record, is as if it
// were not there.
func TestThreadOutOfSight(t *testing.T) {
	f := setup(t)
	hidden := f.start(joe, "team", "not for clients")
	seen := f.start(joe, "client", "for clients")
	elsewhere := comments.Record{Kind: "pack", ID: "p2"}
	for name, c := range map[string]struct {
		record comments.Record
		id     string
	}{
		"another audience": {pack, hidden.ID}, "another record": {elsewhere, seen.ID}, "no thread": {pack, "thr_x"},
		"not an id": {pack, "a\x00b"}, "empty": {pack, ""},
	} {
		for call, err := range map[string]error{
			"Get":    second(f.Get(t.Context(), f.db, mira, c.record, c.id)),
			"Answer": second(f.Answer(t.Context(), f.db, mira, c.record, c.id, "x")),
			"Close":  second(f.Close(t.Context(), f.db, mira, c.record, c.id)),
			"Reopen": second(f.Reopen(t.Context(), f.db, mira, c.record, c.id)),
			"Delete": second(f.Delete(t.Context(), f.db, mira, c.record, c.id, hidden.Comments[0].ID)),
		} {
			wantCode(t, name+", "+call, err, 404, "comment_not_found")
		}
	}
	list := func(c comments.Caller) int {
		p, err := f.List(t.Context(), f.db, c, comments.List{Record: pack})
		if err != nil {
			t.Fatal(err)
		}
		counts, err := f.OpenCounts(t.Context(), f.db, c, "pack", "p1", "p2")
		if err != nil || counts["p1"] != len(p.Threads) || len(counts) != 2 {
			t.Errorf("OpenCounts = %v, %v, want %d and 0", counts, err, len(p.Threads))
		}
		return len(p.Threads)
	}
	if j, m, none := list(joe), list(mira), list(comments.Caller{Author: joe.Author}); j != 2 || m != 1 || none != 0 {
		t.Errorf("threads seen = %d, %d, %d, want 2, 1, 0", j, m, none)
	}
}

func second(_ comments.Thread, err error) error { return err }

func TestCloseAndReopen(t *testing.T) {
	f := setup(t)
	th := f.start(joe, "client", "x")
	got, err := f.Close(t.Context(), f.db, mira, pack, th.ID)
	if err != nil || got.Closed == nil || got.Closed.By != mira.Author {
		t.Fatalf("Close = %+v, %v", got, err)
	}
	if again, err := f.Close(t.Context(), f.db, joe, pack, th.ID); err != nil || again.Closed.By != mira.Author {
		t.Errorf("Close again = %+v, %v, want it as mira closed it", again.Closed, err)
	}
	if fmt.Sprint(f.events) != "[started by joe closed by mira]" {
		t.Errorf("events = %v, want one closed", f.events)
	}
	for range 2 {
		if got, err := f.Reopen(t.Context(), f.db, joe, pack, th.ID); err != nil || got.Closed != nil {
			t.Errorf("Reopen = %+v, %v", got.Closed, err)
		}
	}
}

// gone is a store that reads a thread and then its comments, when the record was deleted between.
type gone struct{ commentstest.MemStore }

func (gone) Get(_ context.Context, _ *mem, r comments.Record, id string) (*comments.Thread, error) {
	return &comments.Thread{ID: id, Record: r, Audience: "team"}, nil
}

func (gone) List(context.Context, *mem, comments.Record, []string, bool, string, int) ([]comments.Thread, error) {
	return []comments.Thread{{ID: "thr_1"}, {ID: "thr_2", Comments: []comments.Comment{{ID: "cmt_1"}}}}, nil
}

func TestThreadDeletedWhileRead(t *testing.T) {
	s := comments.Service[*mem]{Store: gone{}}
	_, err := s.Answer(t.Context(), &mem{}, joe, pack, "thr_1", "a")
	wantCode(t, "answering it", err, 404, "comment_not_found")
	p, err := s.List(t.Context(), &mem{}, joe, comments.List{Record: pack})
	if err != nil || len(p.Threads) != 1 || p.Threads[0].ID != "thr_2" {
		t.Errorf("List = %+v, %v, want the thread that has comments", p.Threads, err)
	}
}

func TestAdd(t *testing.T) {
	f := setup(t)
	in := comments.AddInput{Kind: "pack", ID: "p1", Text: "a", Anchor: "title", Version: 3, Quote: "Hello", Audience: "client"}
	started, err := f.Add(t.Context(), f.db, claude, in)
	if err != nil || started.Record != pack || started.Anchor != "title" || started.Version != 3 || started.Quote != "Hello" ||
		started.Audience != "client" || started.Comments[0].Text != "a" || started.Comments[0].Author != claude.Author {
		t.Fatalf("a new thread = %+v, %v", started, err)
	}
	in = comments.AddInput{Kind: "pack", ID: "p1", Text: "b", Thread: started.ID}
	if got, err := f.Add(t.Context(), f.db, claude, in); err != nil || got.ID != started.ID || len(got.Comments) != 2 {
		t.Errorf("an answer = %+v, %v", got, err)
	}
	// "team" in an answer to the client's thread must not reach the client.
	for name, change := range map[string]func(*comments.AddInput){
		"another audience": func(in *comments.AddInput) { in.Audience = "team" },
		"its own audience": func(in *comments.AddInput) { in.Audience = "client" },
		"an anchor":        func(in *comments.AddInput) { in.Anchor = "title" },
		"a version":        func(in *comments.AddInput) { in.Version = 3 },
		"a quote":          func(in *comments.AddInput) { in.Quote = "Hello" },
	} {
		in := in
		change(&in)
		_, err := f.Add(t.Context(), f.db, claude, in)
		wantCode(t, "an answer with "+name, err, 400, "invalid_answer")
	}
	if got, _ := f.Get(t.Context(), f.db, claude, pack, started.ID); len(got.Comments) != 2 {
		t.Errorf("the thread has %d comments after refused answers, want 2", len(got.Comments))
	}
}

func TestAgents(t *testing.T) {
	f := setup(t)
	persons, own, others := f.start(joe, "team", "a"), f.start(claude, "team", "b"), f.start(other, "team", "c")
	for name, id := range map[string]string{"a person's thread": persons.ID, "another agent's thread": others.ID} {
		_, err := f.Close(t.Context(), f.db, claude, pack, id)
		wantCode(t, "closing "+name, err, 403, "not_yours")
	}
	forMira := claude
	forMira.Author.UserID = "mira"
	_, err := f.Close(t.Context(), f.db, forMira, pack, own.ID)
	wantCode(t, "closing what the same app started for somebody else", err, 403, "not_yours")
	if _, err := f.Close(t.Context(), f.db, claude, pack, own.ID); err != nil {
		t.Errorf("closing its own thread = %v", err)
	}
	_, err = f.Reopen(t.Context(), f.db, claude, pack, own.ID)
	wantCode(t, "Reopen by an agent", err, 403, "person_required")
	_, err = f.Delete(t.Context(), f.db, claude, pack, own.ID, own.Comments[0].ID)
	wantCode(t, "Delete by an agent", err, 403, "person_required")
}

func TestDelete(t *testing.T) {
	f := setup(t)
	th := f.start(claude, "client", "by joe's agent")
	th, err := f.Answer(t.Context(), f.db, mira, pack, th.ID, "by mira")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Delete(t.Context(), f.db, joe, pack, th.ID, th.Comments[1].ID)
	wantCode(t, "deleting somebody else's comment", err, 403, "not_yours")
	_, err = f.Delete(t.Context(), f.db, joe, pack, th.ID, "cmt_x")
	wantCode(t, "deleting none", err, 404, "comment_not_found")
	got, err := f.Delete(t.Context(), f.db, joe, pack, th.ID, th.Comments[0].ID)
	if err != nil || !got.Comments[0].Deleted || got.Comments[0].Text != "" || got.Comments[1].Text != "by mira" {
		t.Errorf("Delete = %+v, %v", got.Comments, err)
	}
	if err := f.EraseUser(t.Context(), f.db, "mira"); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.Get(t.Context(), f.db, joe, pack, th.ID); !got.Comments[1].Deleted || got.Comments[1].Text != "" {
		t.Errorf("after EraseUser = %+v", got.Comments)
	}
	if f.EraseUser(t.Context(), f.db, "") == nil {
		t.Error("EraseUser of nobody = nil, want an error")
	}
}

func TestAFailedEventFailsTheCall(t *testing.T) {
	f := setup(t)
	f.fail = errors.New("the outbox is full")
	err := f.db.InTx(t.Context(), func(tx *mem) error {
		_, err := f.Start(t.Context(), tx, joe, on("team", "x"))
		return err
	})
	if !errors.Is(err, f.fail) {
		t.Errorf("Start = %v, want the event's error", err)
	}
	if p, _ := f.List(t.Context(), f.db, joe, comments.List{Record: pack}); len(p.Threads) != 0 {
		t.Error("the thread was kept")
	}
}

func TestListPages(t *testing.T) {
	f := setup(t)
	for i := range 5 {
		f.start(joe, "team", fmt.Sprint(i))
	}
	var seen []string
	l := comments.List{Record: pack, Limit: 2}
	for range 5 {
		p, err := f.List(t.Context(), f.db, joe, l)
		if err != nil {
			t.Fatal(err)
		}
		for _, th := range p.Threads {
			seen = append(seen, th.Comments[0].Text)
		}
		if l.Before = p.Next; p.Next == "" {
			break
		}
	}
	if fmt.Sprint(seen) != "[4 3 2 1 0]" {
		t.Errorf("paging = %v", seen)
	}
	if p, err := f.List(t.Context(), f.db, joe, comments.List{Record: pack, Before: "\x00"}); err != nil || len(p.Threads) != 0 {
		t.Errorf("List before what is no id = %v, %v", p, err)
	}
}

func TestAnswers(t *testing.T) {
	f := setup(t)
	named := func(id string) string { return strings.ToUpper(id) }
	th := f.start(claude, "team", "<b>")
	if _, err := f.Close(t.Context(), f.db, joe, pack, th.ID); err != nil {
		t.Fatal(err)
	}
	p, _ := f.List(t.Context(), f.db, joe, comments.List{Record: pack, Closed: true})
	b, _ := json.Marshal(p.Answer(mira, named))
	want := `{"threads":[{"id":"` + th.ID + `","audience":"team","closed":{"by":{"name":"JOE"},"at":"2026-01-02T03:04:07.000001Z"},` +
		`"comments":[{"id":"` + th.Comments[0].ID + `","by":{"name":"JOE","agent":"Claude"},"at":"2026-01-02T03:04:06.000001Z","text":"\u003cb\u003e"}]}]}`
	if string(b) != want {
		t.Errorf("the list answers\n%s, want\n%s", b, want)
	}
	if !p.Threads[0].Item(joe, named).Comments[0].Mine {
		t.Error("a comment of the caller's agent is not theirs to delete")
	}
	if b, _ := json.Marshal(comments.Page{}.Answer(joe, named)); string(b) != `{"threads":[]}` {
		t.Errorf("no threads answer %s", b)
	}
}

func TestTools(t *testing.T) {
	type schema struct {
		Properties map[string]struct{ Enum []string }
		Required   []string
	}
	kinds := comments.Kinds{Records: []string{"pack"}, Audiences: both}
	for name, c := range map[string]struct {
		schema   json.RawMessage
		required string
		input    any
	}{
		comments.ToolList:  {comments.ToolListInput(kinds), "[kind id]", comments.ListInput{Closed: true, Before: "x", Limit: 1}},
		comments.ToolAdd:   {comments.ToolAddInput(kinds), "[kind id text]", comments.AddInput{Thread: "x", Anchor: "x", Version: 1, Quote: "x", Audience: "x"}},
		comments.ToolClose: {comments.ToolCloseInput(kinds), "[kind id thread]", comments.CloseInput{}},
	} {
		var got schema
		if err := json.Unmarshal(c.schema, &got); err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(got.Required) != c.required || fmt.Sprint(got.Properties["kind"].Enum) != "[pack]" {
			t.Errorf("%s: %s", name, c.schema)
		}
		var fields map[string]any
		b, _ := json.Marshal(c.input)
		_ = json.Unmarshal(b, &fields)
		if len(fields) != len(got.Properties) {
			t.Errorf("%s: the schema has %d arguments, the input struct %d", name, len(got.Properties), len(fields))
		}
		for field := range fields {
			if _, ok := got.Properties[field]; !ok {
				t.Errorf("%s: the schema lacks %s", name, field)
			}
		}
	}
	if strings.Contains(string(comments.ToolAddInput(comments.Kinds{})), "audience") {
		t.Error("a product without audiences has the argument")
	}
	routes := comments.Routes{List: "GET /c", Start: "POST /c", Answer: "POST /c/1", Close: "POST /c/1/close", Reopen: "POST /c/1/reopen", Delete: "DELETE /c/1/2"}
	have := toolparity.Channels{
		MCP: []string{comments.ToolList, comments.ToolAdd, comments.ToolClose},
		App: []string{routes.List, routes.Start, routes.Answer, routes.Close, routes.Reopen, routes.Delete},
	}
	for _, p := range toolparity.CheckAll(comments.Parity(routes), have) {
		t.Error(p)
	}
}
