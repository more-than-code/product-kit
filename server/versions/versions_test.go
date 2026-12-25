package versions_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/toolparity"
	"github.com/more-than-code/product-kit/server/versions"
	"github.com/more-than-code/product-kit/server/versions/versionstest"
)

var (
	pack  = versions.Record{Kind: "pack", ID: "p1"}
	joe   = versions.Author{UserID: "u1"}
	agent = versions.Author{UserID: "u1", ClientID: "c1", Client: "Claude"}
)

func setup() (*versions.Service[*versionstest.Mem], *versionstest.Mem) {
	return &versions.Service[*versionstest.Mem]{
		Store: versionstest.MemStore{},
		Now:   func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 1234, time.UTC) },
	}, &versionstest.Mem{}
}

func save(base int, document string) versions.Save {
	return versions.Save{Record: pack, Base: base, Document: []byte(document), Author: joe}
}

func must(t *testing.T, s *versions.Service[*versionstest.Mem], db *versionstest.Mem, n versions.Save) versions.Version {
	t.Helper()
	v, saved, err := s.Save(t.Context(), db, n)
	if err != nil || !saved {
		t.Fatalf("Save = saved %v, %v", saved, err)
	}
	return v
}

func TestSave(t *testing.T) {
	s, db := setup()
	document := []byte("one")
	v := must(t, s, db, versions.Save{Record: pack, Document: document, Author: agent, Note: "  first "})
	// The hash is sha256sum's of "one".
	if v.Number != 1 || v.Hash != "7692c3ad3540bb803c020b3aee66cd8887123234ea0c6e7143c0add73ff431ed" || v.Size != 3 ||
		v.Note != "first" || v.Author != agent || v.At.Nanosecond() != 1000 {
		t.Errorf("the first version = %+v", v)
	}
	document[0] = 'X'
	if got, _ := s.Get(t.Context(), db, pack, 1); string(got.Document) != "one" || string(v.Document) != "one" {
		t.Error("the kept document follows the caller's slice")
	}
	if v := must(t, s, db, save(1, "two")); v.Number != 2 {
		t.Errorf("the second number = %d", v.Number)
	}
}

func TestSaveThatChangesNothing(t *testing.T) {
	s, db := setup()
	must(t, s, db, save(0, "one"))
	must(t, s, db, save(1, "two"))
	for _, base := range []int{2, 1} { // 1: a retry of the save that went through
		v, saved, err := s.Save(t.Context(), db, save(base, "two"))
		if err != nil || saved || v.Number != 2 {
			t.Errorf("the same document from %d = %d, saved %v, %v", base, v.Number, saved, err)
		}
	}
	// The text of an older version is a change.
	if v := must(t, s, db, save(2, "one")); v.Number != 3 || v.RestoredFrom != 0 {
		t.Errorf("= %+v", v)
	}
}

// late is a store whose first Newest answers before another save commits.
type late struct {
	versionstest.MemStore
	before func()
}

func (l *late) Newest(ctx context.Context, m *versionstest.Mem, r versions.Record) (*versions.Version, error) {
	v, err := l.MemStore.Newest(ctx, m, r)
	if f := l.before; f != nil {
		l.before = nil
		f()
	}
	return v, err
}

func TestSaveBesideAnother(t *testing.T) {
	for _, c := range []struct {
		other    string
		conflict bool
	}{{"two", false}, {"other", true}} {
		s, db := setup()
		must(t, s, db, save(0, "one"))
		beside := versions.Service[*versionstest.Mem]{Store: &late{before: func() { must(t, s, db, save(1, c.other)) }}}
		v, saved, err := beside.Save(t.Context(), db, save(1, "two"))
		var conflict *versions.Conflict
		if errors.As(err, &conflict) != c.conflict || saved || (!c.conflict && (err != nil || v.Number != 2)) || (c.conflict && conflict.Newest != 2) {
			t.Errorf("beside a save of %q = %d, saved %v, %v", c.other, v.Number, saved, err)
		}
	}
}

func TestSaveRefuses(t *testing.T) {
	s, db := setup()
	s.MaxBytes = 5
	must(t, s, db, save(0, "one"))
	for name, c := range map[string]struct {
		change func(*versions.Save)
		status int
		code   string
	}{
		"stale":       {func(n *versions.Save) { n.Base = 0 }, 409, "version_conflict"},
		"from ahead":  {func(n *versions.Save) { n.Base = 2 }, 409, "version_conflict"},
		"too large":   {func(n *versions.Save) { n.Document = []byte("123456") }, 413, "version_too_large"},
		"long note":   {func(n *versions.Save) { n.Note = strings.Repeat("é", 501) }, 400, "invalid_note"},
		"broken note": {func(n *versions.Save) { n.Note = "a\xff" }, 400, "invalid_note"},
		"zero note":   {func(n *versions.Save) { n.Note = "a\x00b" }, 400, "invalid_note"},
		"no author":   {func(n *versions.Save) { n.Author = versions.Author{} }, 0, ""},
		"no record":   {func(n *versions.Save) { n.Record.ID = "" }, 0, ""},
	} {
		n := save(1, "two")
		c.change(&n)
		_, saved, err := s.Save(t.Context(), db, n)
		if err == nil || saved {
			t.Errorf("%s: saved %v, %v", name, saved, err)
		}
		if status, code, _ := versions.Status(fmt.Errorf("wrapped: %w", err)); status != c.status || code != c.code {
			t.Errorf("%s: Status = %d %s, want %d %s", name, status, code, c.status, c.code)
		}
	}
	n := save(1, "12345")
	n.Note = strings.Repeat("é", 500)
	must(t, s, db, n)
	var conflict *versions.Conflict
	if _, _, err := s.Save(t.Context(), db, save(1, "x")); !errors.As(err, &conflict) || conflict.Fields()["version"] != 2 {
		t.Errorf("a stale save = %v, want a Conflict with the newest number", err)
	}
	other := save(3, "x")
	other.Record.ID = "p2"
	if _, _, err := s.Save(t.Context(), db, other); !errors.As(err, &conflict) || conflict.Newest != 0 {
		t.Errorf("a save from 3 of a record with none = %v", err)
	}
}

func TestRestore(t *testing.T) {
	s, db := setup()
	must(t, s, db, save(0, "one"))
	must(t, s, db, save(1, "two"))
	restore := versions.Restore{Record: pack, Number: 1, Base: 2, Author: joe, Note: "back"}

	for name, c := range map[string]struct {
		change func(*versions.Restore)
		code   string
	}{
		"by an agent":     {func(r *versions.Restore) { r.Author = agent }, "person_required"},
		"of none":         {func(r *versions.Restore) { r.Number = 9 }, "version_not_found"},
		"from a stale to": {func(r *versions.Restore) { r.Base = 1 }, "version_conflict"},
	} {
		r := restore
		c.change(&r)
		_, _, err := s.Restore(t.Context(), db, r)
		if _, code, _ := versions.Status(err); code != c.code {
			t.Errorf("%s: %v, want %s", name, err, c.code)
		}
	}
	v, saved, err := s.Restore(t.Context(), db, restore)
	if err != nil || !saved || v.Number != 3 || v.RestoredFrom != 1 || string(v.Document) != "one" || v.Note != "back" {
		t.Errorf("Restore = %+v, %v, %v", v, saved, err)
	}
	// The newest restored is no change.
	if v, saved, err := s.Restore(t.Context(), db, versions.Restore{Record: pack, Number: 3, Base: 3, Author: joe}); err != nil || saved || v.Number != 3 {
		t.Errorf("Restore of the newest = %d, %v, %v", v.Number, saved, err)
	}
}

func TestCheck(t *testing.T) {
	s, db := setup()
	first := must(t, s, db, save(0, "one"))
	second := must(t, s, db, save(1, "two"))
	if v, err := s.Check(t.Context(), db, pack, first.Ref()); err != nil || string(v.Document) != "one" {
		t.Errorf("Check of an older version = %q, %v", v.Document, err)
	}
	other := pack
	other.ID = "p2"
	for name, c := range map[string]struct {
		record versions.Record
		ref    versions.Ref
	}{
		"another version's hash": {pack, versions.Ref{Number: 1, Hash: second.Hash}},
		"no hash":                {pack, versions.Ref{Number: 1}},
		"no version":             {pack, versions.Ref{Number: 3, Hash: first.Hash}},
		"another record":         {other, first.Ref()},
	} {
		if v, err := s.Check(t.Context(), db, c.record, c.ref); !errors.Is(err, versions.ErrNotExact) || v.Document != nil {
			t.Errorf("%s: %+v, %v, want ErrNotExact", name, v, err)
		}
	}
	// A row somebody changed in the database.
	changed := first
	changed.Number, changed.Document = 3, []byte("not one")
	if err := s.Store.Insert(t.Context(), db, changed); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Check(t.Context(), db, pack, changed.Ref()); !errors.Is(err, versions.ErrNotExact) {
		t.Errorf("a document that is not the hashed one = %v, want ErrNotExact", err)
	}
}

func TestList(t *testing.T) {
	s, db := setup()
	for i := range 5 {
		must(t, s, db, save(i, fmt.Sprint(i)))
	}
	var seen []int
	before := 0
	for range 5 {
		p, err := s.List(t.Context(), db, pack, before, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range p.Versions {
			seen = append(seen, v.Number)
		}
		if before = p.Next; before == 0 {
			break
		}
	}
	if fmt.Sprint(seen) != "[5 4 3 2 1]" {
		t.Errorf("paging = %v", seen)
	}
	if p, _ := s.List(t.Context(), db, pack, 0, 5); p.Next != 0 {
		t.Errorf("Next after exactly all = %d, want 0", p.Next)
	}
}

func TestAnswers(t *testing.T) {
	s, db := setup()
	named := func(id string) string { return map[string]string{"u1": "Joe"}[id] }
	must(t, s, db, versions.Save{Record: pack, Document: []byte("<b>"), Author: agent, Note: "n"})
	p, err := s.List(t.Context(), db, pack, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(p.Answer(named))
	hash := p.Versions[0].Hash
	if want := `{"versions":[{"number":1,"hash":"` + hash + `","at":"2026-01-02T03:04:05.000001Z","by":{"name":"Joe","agent":"Claude"},"note":"n","size":3}]}`; string(got) != want {
		t.Errorf("the list answers\n%s, want\n%s", got, want)
	}
	v, _ := s.Get(t.Context(), db, pack, 1)
	if a := versions.AnswerOf(v, named); a.Document != "<b>" || a.Number != 1 {
		t.Errorf("AnswerOf = %+v", a)
	}
	if got, _ := json.Marshal(versions.Page{}.Answer(named)); string(got) != `{"versions":[]}` {
		t.Errorf("an empty history answers %s", got)
	}
	if by := (versions.Author{UserID: "u1", ClientID: "c1"}).By(named); by.Agent != "c1" {
		t.Errorf("an agent without a name = %+v: it must not read as the person", by)
	}
}

func TestTools(t *testing.T) {
	for name, c := range map[string]struct {
		schema   json.RawMessage
		required string
	}{
		versions.ToolList: {versions.ToolListInput("pack", "script"), "[kind id]"},
		versions.ToolGet:  {versions.ToolGetInput("pack", "script"), "[kind id number]"},
	} {
		var got struct {
			Properties map[string]struct{ Enum []string }
			Required   []string
		}
		if err := json.Unmarshal(c.schema, &got); err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(got.Properties["kind"].Enum) != "[pack script]" || fmt.Sprint(got.Required) != c.required {
			t.Errorf("%s: %s", name, c.schema)
		}
	}
	rows := versions.Parity(versions.Routes{List: "GET /v", Get: "GET /v/1", Restore: "POST /v/1/restore"})
	have := toolparity.Channels{MCP: []string{versions.ToolList, versions.ToolGet}, App: []string{"GET /v", "GET /v/1", "POST /v/1/restore"}}
	for _, p := range toolparity.CheckAll(rows, have) {
		t.Error(p)
	}
}
