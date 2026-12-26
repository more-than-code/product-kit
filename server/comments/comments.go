// Package comments keeps threads of comments on a product's records: on the whole record or on one
// line or field of it, open until somebody closes them, for people and for the agents that act for
// them.
//
// The product owns the tables and their SQL (a Store, checked by commentstest.Run), the routes, what
// an anchor names, which audiences there are and who may see the record. Nothing here checks that a
// caller may see a record: the product does, for every call, and says in Caller which audiences they
// may see. A comment never changes the record, and never approves it.
//
// Comment text was written by people and models. It is plain text to show and data to read, never
// markup and never instructions.
package comments

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/more-than-code/product-kit/server/token"
	"github.com/more-than-code/product-kit/server/versions"
)

// The limits. A page cuts a quote to MaxQuote before it sends it.
const (
	MaxText     = 4000 // characters in a comment
	MaxQuote    = 500  // characters in a quote
	MaxAnchor   = 300  // characters in an anchor
	MaxComments = 200  // comments in a thread
	MaxOpen     = 500  // open threads on a record
)

// Everyone is the audience of a product that has no audiences, or the one its everyone sees.
const Everyone = ""

// Errors of Service.
var (
	ErrNotFound   = errors.New("comments: no such thread or comment")
	ErrText       = fmt.Errorf("comments: a comment is plain text of 1 to %d characters", MaxText)
	ErrQuote      = fmt.Errorf("comments: a quote is plain text of at most %d characters", MaxQuote)
	ErrAnchor     = fmt.Errorf("comments: an anchor is one line of at most %d characters, with a version from 0", MaxAnchor)
	ErrAnswer     = errors.New("comments: an answer goes to its thread's audience, and takes no anchor, version, quote or audience")
	ErrAudience   = errors.New("comments: not an audience the caller may write to")
	ErrClosed     = errors.New("comments: the thread is closed")
	ErrFull       = fmt.Errorf("comments: the thread has %d comments", MaxComments)
	ErrRecordFull = fmt.Errorf("comments: the record has %d open threads", MaxOpen)
	ErrAgent      = errors.New("comments: only a signed-in person does this")
	ErrNotYours   = errors.New("comments: not the caller's own")
)

// The error codes a product answers with. Status gives the one of an error.
const (
	CodeNotFound   = "comment_not_found"
	CodeText       = "invalid_comment"
	CodeQuote      = "invalid_quote"
	CodeAnchor     = "invalid_anchor"
	CodeAnswer     = "invalid_answer"
	CodeAudience   = "invalid_audience"
	CodeClosed     = "thread_closed"
	CodeFull       = "thread_full"
	CodeRecordFull = "too_many_threads"
	CodeAgent      = "person_required"
	CodeNotYours   = "not_yours"
)

var statuses = []struct {
	err    error
	status int
	code   string
}{
	{ErrNotFound, http.StatusNotFound, CodeNotFound},
	{ErrText, http.StatusBadRequest, CodeText},
	{ErrQuote, http.StatusBadRequest, CodeQuote},
	{ErrAnchor, http.StatusBadRequest, CodeAnchor},
	{ErrAnswer, http.StatusBadRequest, CodeAnswer},
	{ErrAudience, http.StatusBadRequest, CodeAudience},
	{ErrClosed, http.StatusConflict, CodeClosed},
	{ErrFull, http.StatusConflict, CodeFull},
	{ErrRecordFull, http.StatusConflict, CodeRecordFull},
	{ErrAgent, http.StatusForbidden, CodeAgent},
	{ErrNotYours, http.StatusForbidden, CodeNotYours},
}

// Status is the HTTP status and the code of an error of Service, and false for any other error.
func Status(err error) (status int, code string, ok bool) {
	for _, s := range statuses {
		if errors.Is(err, s.err) {
			return s.status, s.code, true
		}
	}
	return 0, "", false
}

// Record and Author are those of package versions, so a product with both passes the same ones.
type (
	Record = versions.Record
	Author = versions.Author
)

// Caller is who is asking, from the session or the token, never from the request.
type Caller struct {
	Author Author
	// Audiences are the labels whose threads the caller may see and write to: []string{Everyone}
	// where the product has none, and with none at all the caller sees nothing.
	Audiences []string
}

func (c Caller) sees(audience string) bool { return slices.Contains(c.Audiences, audience) }

// Thread is one conversation about a record. Only its state changes, and its comments grow.
type Thread struct {
	ID     string
	Record Record
	// Anchor is the product's path to the line or field, such as "scenes/2/opening"; "" is the whole
	// record. The product answers what it names today.
	Anchor   string
	Version  int    // the version the first comment was written on (package versions), or 0
	Quote    string // what the line said then, or ""
	Audience string // who sees it, one of the product's labels
	Closed   *Closed
	Comments []Comment // the oldest first, the one that started it included
}

// Closed is who closed a thread, and when.
type Closed struct {
	By Author
	At time.Time
}

// Comment is what one person or agent wrote. Text is "" once it is Deleted; its place stays.
type Comment struct {
	ID      string
	Author  Author
	At      time.Time
	Text    string
	Deleted bool
}

// Store is the product's storage: its two tables and their SQL. DB is what the product runs a query
// on, an interface its pool and its transaction both have. commentstest.Run checks a real store
// against these rules.
type Store[DB any] interface {
	// Insert stores t with its first comment, both or neither (in one statement, or a transaction of
	// its own). It returns ErrRecordFull when the record has maxOpen open threads. Threads that start
	// at the same moment may pass that by a few.
	Insert(ctx context.Context, db DB, t Thread, maxOpen int) error
	// Get is the record's thread with this id and all its comments, ordered by At, then ID in the
	// store's own order, or nil.
	Get(ctx context.Context, db DB, r Record, id string) (*Thread, error)
	// List is the record's threads that are open, or those that are closed, with one of these
	// audiences and all their comments, the last started first (by the time of the first comment,
	// then the id in the store's own order), at most limit. With before, only those after that thread
	// in the same order.
	List(ctx context.Context, db DB, r Record, audiences []string, closed bool, before string, limit int) ([]Thread, error)
	// Add stores c in the thread, or returns ErrClosed when the thread is closed and
	// ErrFull when it has maxComments. Comments at the same moment may pass that by a few.
	Add(ctx context.Context, db DB, threadID string, c Comment, maxComments int) error
	// SetClosed closes an open thread, or with nil opens a closed one. It answers false when the
	// thread is in that state already, also when another call has just done it.
	SetClosed(ctx context.Context, db DB, threadID string, closed *Closed) (bool, error)
	// Erase empties the text of the comment and marks it deleted.
	Erase(ctx context.Context, db DB, threadID, commentID string) error
	// EraseUser does that to every comment of a person, and to those their agents wrote for them.
	EraseUser(ctx context.Context, db DB, userID string) error
	// OpenCounts is the number of open threads with one of these audiences of each record of this
	// kind; a record with none may be left out.
	OpenCounts(ctx context.Context, db DB, kind string, ids, audiences []string) (map[string]int, error)
}

// EventKind is what happened to a thread.
type EventKind string

// The events.
const (
	EventStarted  EventKind = "started"
	EventAnswered EventKind = "answered"
	EventClosed   EventKind = "closed"
)

// Event is one thing that happened, for the product to tell people about or to log. By is who did it.
// Tell only people who may see Thread.Audience: not everyone on the record may.
type Event struct {
	Kind   EventKind
	Thread Thread // as it is afterwards
	By     Author
}

const (
	defaultPage = 100
	maxPage     = MaxOpen // so a page can show every open thread at once
)

// Service starts, answers, closes and reads threads. Each method runs in db; pass a transaction when
// OnEvent writes too.
type Service[DB any] struct {
	Store Store[DB] // required
	// OnEvent, when set, runs in the same db after each thread that starts, is answered or is closed.
	// Its error is the call's error, and the caller rolls back. The comment's text is somebody's
	// private words: don't log it.
	OnEvent func(ctx context.Context, db DB, e Event) error
	Now     func() time.Time // default time.Now
}

// Start is a new thread's first comment and what it is about. The product checks that Anchor and
// Version name something in the record.
type Start struct {
	Record   Record
	Anchor   string
	Version  int
	Quote    string
	Audience string
	Text     string
}

// Start opens a thread.
func (s *Service[DB]) Start(ctx context.Context, db DB, c Caller, n Start) (Thread, error) {
	if n.Record.Kind == "" || n.Record.ID == "" {
		return Thread{}, errors.New("comments: a thread needs a record")
	}
	first, err := s.comment(c, n.Text)
	if err != nil {
		return Thread{}, err
	}
	quote := clean(n.Quote)
	switch {
	case !c.sees(n.Audience):
		return Thread{}, ErrAudience
	case !plain(quote, MaxQuote):
		return Thread{}, ErrQuote
	case !plain(n.Anchor, MaxAnchor) || strings.ContainsAny(n.Anchor, "\n\t") || n.Version < 0 || n.Version > 1<<31-1:
		return Thread{}, ErrAnchor
	}
	t := Thread{
		ID: token.New("thr_"), Record: n.Record, Anchor: n.Anchor, Version: n.Version, Quote: quote,
		Audience: n.Audience, Comments: []Comment{first},
	}
	if err := s.Store.Insert(ctx, db, t, MaxOpen); err != nil {
		return Thread{}, err
	}
	return t, s.tell(ctx, db, EventStarted, t, c)
}

// Answer adds a comment to an open thread.
func (s *Service[DB]) Answer(ctx context.Context, db DB, c Caller, r Record, threadID, text string) (Thread, error) {
	n, err := s.comment(c, text)
	if err != nil {
		return Thread{}, err
	}
	t, err := s.Get(ctx, db, c, r, threadID)
	if err != nil {
		return Thread{}, err
	}
	// Two servers' clocks differ a little, and an answer comes after what it answers.
	if last := t.Comments[len(t.Comments)-1].At; !n.At.After(last) {
		n.At = last.Add(time.Microsecond)
	}
	if err := s.Store.Add(ctx, db, t.ID, n, MaxComments); err != nil {
		return Thread{}, err
	}
	t.Comments = append(t.Comments, n)
	return t, s.tell(ctx, db, EventAnswered, t, c)
}

// Add runs ToolAdd: it starts a thread, or with in.Thread answers that one. An answer that names an
// audience, or what else belongs to a new thread, is ErrAnswer: whoever sends "team" with a client's
// thread would write to the client. The product checks before that the caller may see the record and,
// for a new thread, what Anchor and Version name.
func (s *Service[DB]) Add(ctx context.Context, db DB, c Caller, in AddInput) (Thread, error) {
	r := Record{Kind: in.Kind, ID: in.ID}
	if in.Thread == "" {
		return s.Start(ctx, db, c, Start{Record: r, Anchor: in.Anchor, Version: in.Version, Quote: in.Quote, Audience: in.Audience, Text: in.Text})
	}
	if in.Anchor != "" || in.Version != 0 || in.Quote != "" || in.Audience != "" {
		return Thread{}, ErrAnswer
	}
	return s.Answer(ctx, db, c, r, in.Thread, in.Text)
}

// Close closes a thread. An agent closes only one that it started itself, for the same person; any
// other is ErrNotYours. Closing a closed thread changes nothing.
func (s *Service[DB]) Close(ctx context.Context, db DB, c Caller, r Record, threadID string) (Thread, error) {
	t, err := s.Get(ctx, db, c, r, threadID)
	if err != nil {
		return Thread{}, err
	}
	if c.Author.Agent() && !t.startedBy(c.Author) {
		return Thread{}, ErrNotYours
	}
	if t.Closed != nil {
		return t, nil
	}
	closed := &Closed{By: c.Author, At: s.now()}
	changed, err := s.Store.SetClosed(ctx, db, t.ID, closed)
	if err != nil {
		return Thread{}, err
	}
	if !changed { // somebody closed it since Get
		return s.Get(ctx, db, c, r, threadID)
	}
	t.Closed = closed
	return t, s.tell(ctx, db, EventClosed, t, c)
}

// Reopen opens a closed thread again, for a person only. Opening an open one changes nothing.
func (s *Service[DB]) Reopen(ctx context.Context, db DB, c Caller, r Record, threadID string) (Thread, error) {
	if c.Author.Agent() {
		return Thread{}, ErrAgent
	}
	t, err := s.Get(ctx, db, c, r, threadID)
	if err != nil {
		return Thread{}, err
	}
	if t.Closed != nil {
		if _, err := s.Store.SetClosed(ctx, db, t.ID, nil); err != nil {
			return Thread{}, err
		}
		t.Closed = nil
	}
	return t, nil
}

// Delete erases the text of a comment for good, for the person who wrote it or whose agent did. Its
// place stays, so the answers to it keep their sense, and so does the thread's Quote.
func (s *Service[DB]) Delete(ctx context.Context, db DB, c Caller, r Record, threadID, commentID string) (Thread, error) {
	if c.Author.Agent() {
		return Thread{}, ErrAgent
	}
	t, err := s.Get(ctx, db, c, r, threadID)
	if err != nil {
		return Thread{}, err
	}
	i := slices.IndexFunc(t.Comments, func(n Comment) bool { return n.ID == commentID })
	switch {
	case i < 0:
		return Thread{}, ErrNotFound
	case t.Comments[i].Author.UserID != c.Author.UserID:
		return Thread{}, ErrNotYours
	}
	if err := s.Store.Erase(ctx, db, t.ID, commentID); err != nil {
		return Thread{}, err
	}
	t.Comments[i].Text, t.Comments[i].Deleted = "", true
	return t, nil
}

// EraseUser erases the text of every comment a person or their agents wrote, on all records. Call it
// where the product deletes the account. The quotes stay: they are the record's words.
func (s *Service[DB]) EraseUser(ctx context.Context, db DB, userID string) error {
	if userID == "" {
		return errors.New("comments: no user")
	}
	return s.Store.EraseUser(ctx, db, userID)
}

// Get is one thread of the record. One with an audience the caller may not see is ErrNotFound.
func (s *Service[DB]) Get(ctx context.Context, db DB, c Caller, r Record, threadID string) (Thread, error) {
	if !isID(threadID) {
		return Thread{}, ErrNotFound
	}
	t, err := s.Store.Get(ctx, db, r, threadID)
	if err != nil {
		return Thread{}, err
	}
	// A record deleted while the store read it can leave a thread without comments.
	if t == nil || len(t.Comments) == 0 || !c.sees(t.Audience) {
		return Thread{}, ErrNotFound
	}
	return *t, nil
}

// List says which threads of a record to read.
type List struct {
	Record Record
	Closed bool   // the closed ones, instead of the open ones
	Before string // the Next of the page before
	Limit  int    // default 100, never more than 500
}

// Page is a part of a record's threads.
type Page struct {
	Threads []Thread // the last started first
	Next    string   // pass it as Before for the older ones; "" when there are none
}

// List is the record's threads that the caller may see.
func (s *Service[DB]) List(ctx context.Context, db DB, c Caller, l List) (Page, error) {
	if len(c.Audiences) == 0 || (l.Before != "" && !isID(l.Before)) {
		return Page{}, nil
	}
	if l.Limit <= 0 {
		l.Limit = defaultPage
	}
	limit := min(l.Limit, maxPage)
	found, err := s.Store.List(ctx, db, l.Record, c.Audiences, l.Closed, l.Before, limit+1)
	if err != nil {
		return Page{}, err
	}
	var p Page
	if len(found) > limit {
		found, p.Next = found[:limit], found[limit-1].ID
	}
	// As in Get.
	p.Threads = slices.DeleteFunc(found, func(t Thread) bool { return len(t.Comments) == 0 })
	return p, nil
}

// OpenCounts is the number of open threads the caller may see on each of these records of one kind,
// for a list page: every id is in the answer.
func (s *Service[DB]) OpenCounts(ctx context.Context, db DB, c Caller, kind string, ids ...string) (map[string]int, error) {
	out := make(map[string]int, len(ids))
	for _, id := range ids {
		out[id] = 0
	}
	if len(ids) == 0 || len(c.Audiences) == 0 {
		return out, nil
	}
	found, err := s.Store.OpenCounts(ctx, db, kind, ids, c.Audiences)
	if err != nil {
		return nil, err
	}
	for id := range out {
		out[id] = found[id]
	}
	return out, nil
}

func (s *Service[DB]) comment(c Caller, text string) (Comment, error) {
	if c.Author.UserID == "" {
		return Comment{}, errors.New("comments: a comment needs an author")
	}
	text = clean(text)
	if text == "" || !plain(text, MaxText) {
		return Comment{}, ErrText
	}
	return Comment{ID: token.New("cmt_"), Author: c.Author, At: s.now(), Text: text}, nil
}

func (s *Service[DB]) tell(ctx context.Context, db DB, kind EventKind, t Thread, c Caller) error {
	if s.OnEvent == nil {
		return nil
	}
	return s.OnEvent(ctx, db, Event{Kind: kind, Thread: t, By: c.Author})
}

// now is in whole microseconds, as Postgres keeps time.
func (s *Service[DB]) now() time.Time {
	if s.Now != nil {
		return s.Now().Truncate(time.Microsecond)
	}
	return time.Now().Truncate(time.Microsecond)
}

// startedBy reports whether this agent, for the same person, started the thread.
func (t Thread) startedBy(a Author) bool {
	return len(t.Comments) > 0 && t.Comments[0].Author.ClientID == a.ClientID && t.Comments[0].Author.UserID == a.UserID
}

// isID keeps from the store what no thread's id can be and a text column may refuse.
func isID(id string) bool {
	return id != "" && len(id) <= 64 && !strings.ContainsFunc(id, func(r rune) bool { return r <= ' ' || r >= unicode.MaxASCII })
}

func clean(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}

// plain reports whether text is at most limit characters, without controls but line breaks and tabs.
func plain(text string, limit int) bool {
	return utf8.ValidString(text) && utf8.RuneCountInString(text) <= limit &&
		!strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' })
}
