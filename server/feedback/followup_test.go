package feedback_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/feedback"
	"github.com/more-than-code/product-kit/server/feedback/feedbacktest"
	"github.com/more-than-code/product-kit/server/jsjson"
)

func (s *setup) sender(t *testing.T) *feedback.Sender[memTx] {
	t.Helper()
	sender, err := feedback.New(s.config)
	if err != nil {
		t.Fatal(err)
	}
	return sender
}

// filed is a setup in which user 7 has sent micReport.
func filed(t *testing.T) *setup {
	t.Helper()
	s := newSetup(t)
	if _, err := s.send(t, learner("7"), micReport()); err != nil {
		t.Fatal(err)
	}
	return s
}

func note(n int) feedback.Addition {
	return feedback.Addition{ID: fmt.Sprintf("7c1d2c6e-8f1a-4e3b-9c5d-%012x", n), ReportID: reportID, Note: "It also stops at night."}
}

func refuse(status int, code string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"error":"`+code+`"}`)
	}
}

func picture(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestAdd(t *testing.T) {
	s := filed(t)
	a := note(1)
	a.Note = " Mail me@example.com \n"
	at, err := s.sender(t).Add(t.Context(), "7", a, nil)
	if err != nil || !at.Equal(now) {
		t.Fatalf("Add = %s, %v", at, err)
	}
	key := feedback.Key("tutored", "7", reportID)
	p := s.dd.Posts()[1]
	sameJSON(t, p.Body, `{"report_key":"`+key+`","note":"Mail [redacted-email]"}`)
	if p.Path != "/api/intake/reports/additions" || p.Key == "" || p.Key == key || strings.Contains(p.Key, a.ID) || p.Authorization != "Bearer "+s.dd.Token {
		t.Errorf("request %+v", p)
	}

	// Sent again: nothing goes out, also with the id in capitals, at a limit or while not connected.
	s.config.Now = func() time.Time { return now.Add(time.Hour) }
	s.config.Token = func(context.Context) (string, string, error) { return "", "", nil }
	a.ID, a.ReportID = strings.ToUpper(a.ID), strings.ToUpper(a.ReportID)
	if at, err = s.sender(t).Add(t.Context(), "7", a, nil); err != nil || !at.Equal(now) || len(s.dd.Posts()) != 2 {
		t.Errorf("again: %s, %v, %d posts", at, err, len(s.dd.Posts()))
	}
	want := feedback.AdditionRow{
		UserID: "7", CreatedAt: now, Addition: feedback.Addition{ID: note(1).ID, ReportID: reportID, Note: "Mail [redacted-email]"},
	}
	if rows := s.store.Additions(); len(rows) != 1 || rows[0] != want {
		t.Errorf("stored %+v, want %+v", rows, want)
	}
}

func TestAddPictures(t *testing.T) {
	s := filed(t)
	a := note(1)
	a.Note = ""
	if _, err := s.sender(t).Add(t.Context(), "7", a, [][]byte{picture(t), picture(t)}); err != nil {
		t.Fatal(err)
	}
	p := s.dd.Posts()[1]
	if len(p.Pictures) != 2 || p.Pictures[0].Name != "picture-1.png" || p.Fields["note"] != "" || p.Fields["report_key"] != feedback.Key("tutored", "7", reportID) {
		t.Errorf("form %+v", p)
	}
	if rows := s.store.Additions(); len(rows) != 1 || rows[0].Pictures != 2 {
		t.Errorf("stored %+v", rows)
	}
	big := append(picture(t), make([]byte, feedback.MaxAdditionPictureBytes)...)
	var invalid *feedback.Invalid
	if _, err := s.sender(t).Add(t.Context(), "7", note(2), [][]byte{big}); !errors.As(err, &invalid) || invalid.Code != feedback.CodeInvalidPictures {
		t.Errorf("a picture over the limit: %v", err)
	}
}

func TestAddRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		user   string
		change func(*setup, *feedback.Addition)
		want   error
		posts  int
	}{
		"another user's report": {"8", func(*setup, *feedback.Addition) {}, feedback.ErrNotFound, 0},
		"no such report":        {"7", func(_ *setup, a *feedback.Addition) { a.ReportID = a.ID }, feedback.ErrNotFound, 0},
		"not connected": {"7", func(s *setup, _ *feedback.Addition) {
			s.config.Token = func(context.Context) (string, string, error) { return "", "", nil }
		}, feedback.ErrUnavailable, 0},
		"closed":              {"7", func(s *setup, _ *feedback.Addition) { s.dd.Answer(refuse(409, "item_closed")) }, feedback.ErrClosed, 1},
		"full":                {"7", func(s *setup, _ *feedback.Addition) { s.dd.Answer(refuse(409, "report_full")) }, feedback.ErrFull, 1},
		"unknown":             {"7", func(s *setup, _ *feedback.Addition) { s.dd.Answer(refuse(409, "report_unknown")) }, feedback.ErrGone, 1},
		"deleted there":       {"7", func(s *setup, _ *feedback.Addition) { s.dd.Answer(refuse(410, "report_deleted")) }, feedback.ErrGone, 1},
		"no such route yet":   {"7", func(s *setup, _ *feedback.Addition) { s.dd.Answer(refuse(404, "not_found")) }, feedback.ErrNotSent, 1},
		"not an answer":       {"7", func(s *setup, _ *feedback.Addition) { s.dd.Answer(func(http.ResponseWriter, *http.Request) {}) }, feedback.ErrNotSent, 1},
		"another conflict":    {"7", func(s *setup, _ *feedback.Addition) { s.dd.Answer(refuse(409, "SECRET")) }, feedback.ErrNotSent, 1},
		"too many requests":   {"7", func(s *setup, _ *feedback.Addition) { s.dd.Answer(refuse(429, "rate_limited")) }, feedback.ErrNotSent, 1},
		"the token was ended": {"7", func(s *setup, _ *feedback.Addition) { s.dd.Token = "another" }, feedback.ErrUnavailable, 1},
	} {
		t.Run(name, func(t *testing.T) {
			s := filed(t)
			token, ended := s.dd.Token, ""
			s.config.Token = func(context.Context) (string, string, error) { return token, "con_1", nil }
			s.config.Ended = func(_ context.Context, id string) { ended = id }
			a := note(1)
			c.change(s, &a)
			if _, err := s.sender(t).Add(t.Context(), c.user, a, nil); !errors.Is(err, c.want) {
				t.Errorf("error %v, want %v", err, c.want)
			}
			if n := len(s.dd.Posts()) - 1; n != c.posts {
				t.Errorf("%d requests, want %d", n, c.posts)
			}
			if len(s.store.Additions()) != 0 || strings.Contains(s.log.String(), "SECRET") {
				t.Errorf("stored %+v, log %s", s.store.Additions(), s.log.String())
			}
			if (ended == "con_1") != (name == "the token was ended") {
				t.Errorf("Ended was told %q", ended)
			}
		})
	}
}

func TestAddInvalid(t *testing.T) {
	s := filed(t)
	s.config.Redact = func(s string) string { return strings.ReplaceAll(s, "gone", "") }
	for name, c := range map[string]struct {
		change func(*feedback.Addition)
		code   string
	}{
		"id":              {func(a *feedback.Addition) { a.ID = "x" }, feedback.CodeInvalidAdditionID},
		"nothing in it":   {func(a *feedback.Addition) { a.Note = " \n" }, feedback.CodeInvalidNote},
		"nothing left":    {func(a *feedback.Addition) { a.Note = "gone" }, feedback.CodeInvalidNote},
		"a too long note": {func(a *feedback.Addition) { a.Note = strings.Repeat("x", feedback.MaxNote+1) }, feedback.CodeInvalidNote},
	} {
		a := note(1)
		c.change(&a)
		_, err := s.sender(t).Add(t.Context(), "7", a, nil)
		if status, code, ok := feedback.Status(err); !ok || status != 400 || code != c.code {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(s.dd.Posts()) != 1 {
		t.Error("an invalid addition was sent")
	}
	// Redaction can make a note longer than Defect Drainer takes.
	s.config.Redact = func(s string) string { return strings.ReplaceAll(s, "x", "[x]") }
	a := note(1)
	a.Note = strings.Repeat("x", feedback.MaxNote)
	if _, err := s.sender(t).Add(t.Context(), "7", a, nil); err != nil || jsjson.Len16(s.store.Additions()[0].Note) > feedback.MaxNote {
		t.Errorf("a note made longer: %v", err)
	}
}

func TestAddLimits(t *testing.T) {
	s := filed(t)
	second := micReport()
	second.ID = note(99).ID
	if _, err := s.send(t, learner("7"), second); err != nil {
		t.Fatal(err)
	}
	s.config.AdditionsPerReport, s.config.AdditionsPerDay = 2, 3
	add := func(n int, report string) error {
		a := note(n)
		a.ReportID = report
		_, err := s.sender(t).Add(t.Context(), "7", a, nil)
		return err
	}
	for i, want := range []error{nil, nil, feedback.ErrFull} {
		if err := add(i, reportID); !errors.Is(err, want) {
			t.Errorf("addition %d: %v, want %v", i, err, want)
		}
	}
	for i, want := range []error{nil, feedback.ErrDailyLimit} {
		if err := add(10+i, second.ID); !errors.Is(err, want) {
			t.Errorf("addition %d to the second: %v, want %v", i, err, want)
		}
	}
	s.config.Now = func() time.Time { return now.Add(24*time.Hour + time.Microsecond) }
	if err := add(11, second.ID); err != nil {
		t.Errorf("a day later: %v", err)
	}
}

func TestDelete(t *testing.T) {
	s := filed(t)
	if _, err := s.sender(t).Add(t.Context(), "7", note(1), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.sender(t).Delete(t.Context(), "8", reportID); !errors.Is(err, feedback.ErrNotFound) || len(s.dd.Posts()) != 2 {
		t.Errorf("another user's report: %v", err)
	}
	// Out of reach, or an answer that makes no sense: nothing changes, so it can be tried again.
	for _, h := range []http.HandlerFunc{refuse(503, "x"), refuse(404, "not_found"), func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{}`) }} {
		s.dd.Answer(h)
		if _, err := s.sender(t).Delete(t.Context(), "7", reportID); !errors.Is(err, feedback.ErrNotSent) || s.store.Rows()[0].Report.Title == "" {
			t.Errorf("refused: %v, stored %+v", err, s.store.Rows())
		}
	}
	s.dd.Answer(refuse(409, "report_unknown"))
	if _, err := s.sender(t).Delete(t.Context(), "7", reportID); !errors.Is(err, feedback.ErrGone) || s.store.Rows()[0].Report.Title == "" {
		t.Errorf("unknown there: %v", err)
	}
	s.dd.Answer(nil)

	got, err := s.sender(t).Delete(t.Context(), "7", strings.ToUpper(reportID))
	if err != nil || got != feedback.Removed {
		t.Fatalf("Delete = %q, %v", got, err)
	}
	posts := s.dd.Posts()
	last := posts[len(posts)-1]
	sameJSON(t, last.Body, `{"report_key":"`+feedback.Key("tutored", "7", reportID)+`"}`)
	if last.Path != "/api/intake/reports/delete" {
		t.Errorf("path %s", last.Path)
	}
	if r := s.store.Rows()[0].Report; r.Title != "" || r.Details != "" || r.Route != "" || s.store.Additions()[0].Note != "" {
		t.Errorf("text is left: %+v %+v", r, s.store.Additions())
	}
	if got, err := s.sender(t).Delete(t.Context(), "7", reportID); err != nil || got != "" {
		t.Errorf("again: %q, %v", got, err)
	}
	if _, err := s.sender(t).Add(t.Context(), "7", note(2), nil); !errors.Is(err, feedback.ErrGone) {
		t.Errorf("Add to a deleted report: %v", err)
	}
	// A late retry of the report files nothing, and it still counts toward the day.
	if saved, err := s.send(t, learner("7"), micReport()); err != nil || !saved.Deleted {
		t.Errorf("sent again: %+v, %v", saved, err)
	}
	from := learner("7")
	from.DailyLimit = 1
	next := micReport()
	next.ID = note(3).ID
	if _, err := s.send(t, from, next); !errors.Is(err, feedback.ErrDailyLimit) {
		t.Errorf("the limit was refilled: %v", err)
	}
	if len(s.dd.Posts()) != len(posts) {
		t.Error("something more was sent")
	}
}

func TestCheck(t *testing.T) {
	d := micReport().Draft
	d.Details += " me@example.com"
	for name, c := range map[string]struct {
		answer string
		want   feedback.Match
	}{
		"none":          {`{"match":"none"}`, feedback.Match{}},
		"exists":        {`{"match":"exists","match_id":"m1","summary":"not for others"}`, feedback.Match{ID: "m1"}},
		"summary":       {`{"match":"summary","match_id":"m1","summary":" Dark\nmode "}`, feedback.Match{ID: "m1", Summary: "Dark mode"}},
		"long summary":  {`{"match":"summary","match_id":"m1","summary":"` + strings.Repeat("x", 200) + `"}`, feedback.Match{ID: "m1", Summary: strings.Repeat("x", 120)}},
		"emoji":         {`{"match":"summary","match_id":"m1","summary":"` + strings.Repeat("🌙", 120) + `"}`, feedback.Match{ID: "m1", Summary: strings.Repeat("🌙", 120)}},
		"no code":       {`{"match":"exists"}`, feedback.Match{}},
		"a broken code": {`{"match":"exists","match_id":"a b"}`, feedback.Match{}},
		"another word":  {`{"match":"maybe","match_id":"m1"}`, feedback.Match{}},
		"not JSON":      {`x`, feedback.Match{}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSetup(t)
			s.dd.Answer(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, c.answer) })
			if got := s.sender(t).Check(t.Context(), d); got != c.want {
				t.Errorf("Check = %+v, want %+v", got, c.want)
			}
			p := s.dd.Posts()[0]
			sameJSON(t, p.Body, `{"kind":"defect","title":"The mic stops after one word","details":"In chat, the mic stops listening after the first word. [redacted-email]"}`)
			if p.Path != "/api/intake/check" || p.Key != "" {
				t.Errorf("request %+v", p)
			}
		})
	}
	t.Run("failures are no match", func(t *testing.T) {
		s := newSetup(t)
		for _, h := range []http.HandlerFunc{refuse(403, "insufficient_scope"), refuse(404, "not_found"), refuse(503, "check_unavailable")} {
			s.dd.Answer(h)
			if got := s.sender(t).Check(t.Context(), d); got != (feedback.Match{}) {
				t.Errorf("Check = %+v", got)
			}
		}
		n := len(s.dd.Posts())
		s.sender(t).Check(t.Context(), feedback.Draft{Kind: "defect"})
		s.config.Token = func(context.Context) (string, string, error) { return "", "", nil }
		s.sender(t).Check(t.Context(), d)
		if len(s.dd.Posts()) != n {
			t.Error("asked with an empty draft or while not connected")
		}
		var ended string
		s.config.Token = func(context.Context) (string, string, error) { return "old", "con_1", nil }
		s.config.Ended = func(_ context.Context, id string) { ended = id }
		if got := s.sender(t).Check(t.Context(), d); got != (feedback.Match{}) || ended != "con_1" {
			t.Errorf("a refused token: %+v, ended %q", got, ended)
		}
	})
}

func TestSummaries(t *testing.T) {
	idea := feedback.Summary{Kind: "requirement", Line: "Dark mode for drills 🌙"}
	problem := feedback.Summary{Kind: "defect", Line: "The mic stops early"}
	s := newSetup(t)
	s.dd.Approved(idea, problem)
	for kind, want := range map[string]struct {
		body string
		list []feedback.Summary
	}{
		"":            {`{}`, []feedback.Summary{idea, problem}},
		"requirement": {`{"kind":"requirement"}`, []feedback.Summary{idea}},
		"defect":      {`{"kind":"defect"}`, []feedback.Summary{problem}},
	} {
		got, err := s.sender(t).Summaries(t.Context(), kind)
		if err != nil || !slices.Equal(got, want.list) {
			t.Errorf("%q: %+v, %v", kind, got, err)
		}
		posts := s.dd.Posts()
		p := posts[len(posts)-1]
		sameJSON(t, p.Body, want.body)
		if p.Path != "/api/intake/summaries" || p.Key != "" {
			t.Errorf("request %+v", p)
		}
	}
	n := len(s.dd.Posts())
	var invalid *feedback.Invalid
	if _, err := s.sender(t).Summaries(t.Context(), "idea"); !errors.As(err, &invalid) || invalid.Code != feedback.CodeInvalidKind || len(s.dd.Posts()) != n {
		t.Errorf("another kind: %v", err)
	}
	s.dd.Approved()
	if got, err := s.sender(t).Summaries(t.Context(), ""); err != nil || got == nil || len(got) != 0 {
		t.Errorf("none approved: %#v, %v", got, err)
	}

	answer := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }
	}
	// One line each, and nothing that is not a problem or an idea.
	s.dd.Answer(answer(`{"summaries":[{"kind":"defect","summary":" a\nb "},{"kind":"secret","summary":"x"},{"kind":"defect","summary":" "},{"kind":"defect","summary":"` + strings.Repeat("y", 200) + `"}]}`))
	want := []feedback.Summary{{Kind: "defect", Line: "a b"}, {Kind: "defect", Line: strings.Repeat("y", 120)}}
	if got, err := s.sender(t).Summaries(t.Context(), ""); err != nil || !slices.Equal(got, want) {
		t.Errorf("cleaned: %+v, %v", got, err)
	}
	// No list is not an empty list.
	for _, h := range []http.HandlerFunc{answer(`{}`), answer(`x`), refuse(403, "insufficient_scope"), refuse(404, "not_found"), refuse(429, "rate_limited"), refuse(500, "internal")} {
		s.dd.Answer(h)
		if got, err := s.sender(t).Summaries(t.Context(), ""); got != nil || !errors.Is(err, feedback.ErrUnavailable) {
			t.Errorf("no list: %+v, %v", got, err)
		}
	}
	n = len(s.dd.Posts())
	s.config.Token = func(context.Context) (string, string, error) { return "", "", nil }
	if _, err := s.sender(t).Summaries(t.Context(), ""); !errors.Is(err, feedback.ErrUnavailable) || len(s.dd.Posts()) != n {
		t.Errorf("not connected: %v", err)
	}
	broken := errors.New("the database is down")
	s.config.Token = func(context.Context) (string, string, error) { return "", "", broken }
	if _, err := s.sender(t).Summaries(t.Context(), ""); !errors.Is(err, broken) {
		t.Errorf("an error of Token: %v", err)
	}
	var ended string
	s.config.Token = func(context.Context) (string, string, error) { return "old", "con_1", nil }
	s.config.Ended = func(_ context.Context, id string) { ended = id }
	if _, err := s.sender(t).Summaries(t.Context(), ""); !errors.Is(err, feedback.ErrUnavailable) || ended != "con_1" {
		t.Errorf("a refused token: %v, ended %q", err, ended)
	}
}

func TestMeToo(t *testing.T) {
	s := newSetup(t)
	s.dd.Similar("m1", "")
	r := micReport()
	r.MatchID = s.sender(t).Check(t.Context(), r.Draft).ID
	saved, err := s.sender(t).SendWithPictures(t.Context(), learner("7"), r, [][]byte{picture(t)})
	if err != nil || saved.ItemID != "" {
		t.Fatalf("joined: %+v, %v", saved, err)
	}
	if p := s.dd.Posts()[1]; p.Fields["match_id"] != "m1" {
		t.Errorf("fields %v", p.Fields)
	}
	row := s.store.Rows()[0]
	if row.ItemID != "" || row.Report.MatchID != "" || row.Reference != feedbacktest.Reference(feedback.Key("tutored", "7", reportID)) {
		t.Errorf("stored %+v", row)
	}
	// It is the person's own report: they can add to it and delete it.
	if _, err := s.sender(t).Add(t.Context(), "7", note(1), nil); err != nil {
		t.Error(err)
	}
	if got, err := s.sender(t).Delete(t.Context(), "7", reportID); err != nil || got != feedback.Erased {
		t.Errorf("Delete = %q, %v", got, err)
	}

	// The match no longer holds: the report is filed as its own, and nothing is lost.
	s.dd.Similar("", "")
	r.ID = note(5).ID
	r.MatchID = "m1"
	before := len(s.dd.Posts())
	if saved, err = s.send(t, learner("7"), r); err != nil || saved.ItemID != feedbacktest.ItemID(feedback.Key("tutored", "7", r.ID)) {
		t.Errorf("match gone: %+v, %v", saved, err)
	}
	posts := s.dd.Posts()[before:]
	var body map[string]any
	if len(posts) != 2 || posts[0].Key != posts[1].Key || json.Unmarshal(posts[1].Body, &body) != nil || body["match_id"] != nil {
		t.Errorf("posts %+v", posts)
	}

	// It joined, the answer was lost, and the person then sends it as their own: it stays joined.
	s.dd.Answer(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"joined":true,"duplicate":true}`)
	})
	r.ID, r.MatchID = note(6).ID, ""
	if saved, err := s.send(t, learner("7"), r); err != nil || saved.ItemID != "" {
		t.Errorf("joined before: %+v, %v", saved, err)
	}
	r.ID = note(7).ID
	s.config.Store = plainStore{s.store} // it could mix up two reports without an item
	if _, err := s.send(t, learner("7"), r); !errors.Is(err, feedback.ErrNotSent) {
		t.Errorf("joined, in a store that can't hold it: %v", err)
	}
}

// plainStore is a product's store from before FollowUpStore.
type plainStore struct{ feedback.Store[memTx] }

func TestFollowUpsNeedTheStore(t *testing.T) {
	s := filed(t)
	s.config.Store = plainStore{s.store}
	r := micReport()
	r.ID, r.MatchID = note(1).ID, "m1"
	saved, err := s.send(t, learner("7"), r) // the match is ignored: filed as its own
	if err != nil || saved.ItemID != feedbacktest.ItemID(feedback.Key("tutored", "7", r.ID)) {
		t.Errorf("a report with a match: %+v, %v", saved, err)
	}
	posts := s.dd.Posts()
	if len(posts) != 2 || strings.Contains(string(posts[1].Body), "match_id") {
		t.Errorf("posts %+v", posts)
	}
	_, addErr := s.sender(t).Add(t.Context(), "7", note(1), nil)
	_, deleteErr := s.sender(t).Delete(t.Context(), "7", reportID)
	if addErr == nil || deleteErr == nil || len(s.dd.Posts()) != 2 {
		t.Errorf("%v, %v", addErr, deleteErr)
	}
}

func TestReadAddition(t *testing.T) {
	read := func(body string) (feedback.Addition, error) {
		v, err := jsjson.Parse([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		return feedback.ReadAddition(v)
	}
	id := note(10).ID
	a, err := read(`{"addition_id":"` + strings.ToUpper(id) + `","note":" x ","report_id":"y"}`)
	if want := (feedback.Addition{ID: id, Note: "x"}); err != nil || a != want {
		t.Errorf("%+v, %v", a, err)
	}
	if a, err = read(`{"addition_id":"` + id + `"}`); err != nil || a.Note != "" {
		t.Errorf("no note: %+v, %v", a, err)
	}
	for body, code := range map[string]string{
		`{}`: feedback.CodeInvalidAdditionID, `[]`: feedback.CodeInvalidBody, `{"addition_id":"` + id + `","note":3}`: feedback.CodeInvalidNote,
	} {
		var invalid *feedback.Invalid
		if _, err := read(body); !errors.As(err, &invalid) || invalid.Code != code {
			t.Errorf("%s: %v", body, err)
		}
	}
}
