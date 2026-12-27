package approval

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"testing"
)

func TestParseChoices(t *testing.T) {
	offered := []string{"library", "reports", "creates"}
	for name, c := range map[string]struct {
		offered, without []string
		want             Choices
		err              error
	}{
		"as the screen opens":    {offered, []string{"creates"}, Choices{"library": true, "reports": true, "creates": false}, nil},
		"one area switched off":  {offered, []string{"library", "creates"}, Choices{"library": false, "reports": true, "creates": false}, nil},
		"nothing arrived":        {offered, nil, Choices{"library": true, "reports": true, "creates": true}, nil},
		"no row for new records": {[]string{"library"}, nil, Choices{"library": true, "creates": false}, nil},
		"an area not shown":      {offered, []string{"library", "profile"}, nil, ErrNotOffered},
		"creates not shown":      {[]string{"library"}, []string{"creates"}, nil, ErrNotOffered},
		"deletes":                {offered, []string{"deletes"}, nil, ErrNotOffered},
		"nothing offered":        {nil, []string{"library"}, nil, ErrNotOffered},
	} {
		got, err := ParseChoices(c.offered, c.without)
		if !errors.Is(err, c.err) || !maps.Equal(got, c.want) || (got == nil) != (c.want == nil) {
			t.Errorf("%s: ParseChoices = %v, %v, want %v, %v", name, got, err, c.want, c.err)
		}
	}
}

func TestChoicesSet(t *testing.T) {
	before := DefaultChoices()
	got, err := before.Set([]string{"library"}, "library", false)
	if err != nil || !maps.Equal(got, Choices{"library": false, "creates": false}) {
		t.Errorf("Set = %v, %v", got, err)
	}
	if !maps.Equal(before, DefaultChoices()) {
		t.Error("Set changed the choices it was called on")
	}
	if got, err := before.Set([]string{"library"}, "reports", false); got != nil || !errors.Is(err, ErrNotOffered) {
		t.Errorf("Set of a key not offered = %v, %v", got, err)
	}
	if got, err := Choices(nil).Set([]string{"library"}, "library", true); err != nil || !got.Waits("library") {
		t.Errorf("Set on nil choices = %v, %v", got, err)
	}
}

func TestDecideFor(t *testing.T) {
	g := Gate{
		Gated: map[string]Kind{
			"update_note": Edits, "update_report": Edits, "forgotten": Edits, "publish": Edits, "create_note": Creates,
			"draft_report": Creates, "delete_note": Deletes, "save_page": Creates, "change_pattern": Edits, "misnamed": Edits,
		},
		NotGated: map[string]string{"send_message": "changes no record", "excused_always": "wrongly listed twice"},
		Always:   map[string]string{"publish": "shows it to others", "draft_report": "sends it out", "excused_always": "shares"},
		Area:     map[string]string{"update_note": "library", "update_report": "reports", "publish": "reports", "delete_note": "library", "change_pattern": "library", "misnamed": "creates"},
		KindOf: func(tool string, args json.RawMessage) Kind {
			switch {
			case tool == "save_page" && string(args) == `{"base":1}`:
				return Edits
			case tool == "change_pattern" && string(args) == `{"op":"delete"}`:
				return Deletes
			case tool == "delete_note" && string(args) != `{}`:
				return Kind(args[1 : len(args)-1])
			}
			return ""
		},
	}
	free := Choices{"library": false, "reports": false, "creates": false, "deletes": false, "edits": false, "": false}
	library := Choices{"library": false, "reports": true, "creates": true}
	for name, c := range map[string]struct {
		c        Choices
		tool     string
		readOnly bool
		args     string
		kind     Kind
		held     bool
	}{
		"edit in an area that asks":                 {DefaultChoices(), "update_note", false, `{}`, Edits, true},
		"edit in an area switched off":              {library, "update_note", false, `{}`, Edits, false},
		"edit in another area":                      {library, "update_report", false, `{}`, Edits, true},
		"edit without an area":                      {free, "forgotten", false, `{}`, Edits, true},
		"new record as it starts":                   {DefaultChoices(), "create_note", false, `{}`, Creates, false},
		"new record that asks":                      {library, "create_note", false, `{}`, Creates, true},
		"new record, no stored choices":             {nil, "create_note", false, `{}`, Creates, true},
		"delete, everything switched off":           {free, "delete_note", false, `{}`, Deletes, true},
		"always, everything switched off":           {free, "publish", false, `{}`, Edits, true},
		"always, a new record":                      {free, "draft_report", false, `{}`, Creates, true},
		"always, not gated":                         {free, "excused_always", false, `{}`, Edits, true},
		"unlisted, everything switched off":         {free, "new_tool", false, `{}`, Edits, true},
		"KindOf: a delete tool made a create":       {free, "delete_note", false, `{creates}`, Creates, true},
		"KindOf: a delete tool made an edit":        {free, "delete_note", false, `{edits}`, Edits, true},
		"an area named like a kind":                 {free, "misnamed", false, `{}`, Edits, true},
		"read-only":                                 {nil, "get_note", true, `{}`, "", false},
		"not gated":                                 {nil, "send_message", false, `{}`, "", false},
		"gated, wrongly marked read-only":           {DefaultChoices(), "update_note", true, `{}`, Edits, true},
		"KindOf: a create that edits, no area":      {free, "save_page", false, `{"base":1}`, Edits, true},
		"KindOf: an edit that deletes, area is off": {free, "change_pattern", false, `{"op":"delete"}`, Deletes, true},
	} {
		kind, held := g.DecideFor(c.c, c.tool, c.readOnly, json.RawMessage(c.args))
		if kind != c.kind || held != c.held {
			t.Errorf("%s: DecideFor = %q, %v, want %q, %v", name, kind, held, c.kind, c.held)
		}
	}

	off := Settings{Edits: false, Deletes: false, Creates: false}
	for _, tool := range []string{"publish", "draft_report", "excused_always"} {
		if _, held := g.Decide(off, tool, false, nil); !held {
			t.Errorf("Decide lets %s through, which is in Always", tool)
		}
	}
}

func TestCheckAreasAndAlways(t *testing.T) {
	tools := []ToolInfo{{Name: "update_note"}, {Name: "publish"}, {Name: "create_note"}, {Name: "send_message"}}
	gated := map[string]Kind{"update_note": Edits, "publish": Edits, "create_note": Creates}
	excused := map[string]string{"send_message": "changes no record"}
	always := map[string]string{"publish": "shows it to others"}
	area := map[string]string{"update_note": "library"}

	for name, c := range map[string]struct {
		g    Gate
		want []string
	}{
		"clean":                {Gate{Gated: gated, NotGated: excused, Always: always, Area: area}, nil},
		"areas not used":       {Gate{Gated: gated, NotGated: excused}, nil},
		"edit without an area": {Gate{Gated: gated, NotGated: excused, Area: area}, []string{"publish: edits but is in neither Area nor Always"}},
		"always without a reason, not gated": {
			Gate{Gated: gated, NotGated: excused, Always: map[string]string{"publish": " ", "send_message": "sends"}},
			[]string{"publish: is in Always without a reason", "send_message: is in Always but not in Gated"}},
		"area of a tool that is not gated": {
			Gate{Gated: gated, NotGated: excused, Always: always, Area: map[string]string{"update_note": "library", "gone": "library"}},
			[]string{"gone: is in Area but not in Gated"}},
		"area names": {
			Gate{Gated: gated, NotGated: excused, Area: map[string]string{"update_note": "creates", "publish": ""}},
			[]string{`publish: has the area "", which is empty or the name of a kind`, `update_note: has the area "creates", which is empty or the name of a kind`}},
	} {
		if got := c.g.Check(tools); !slices.Equal(got, c.want) {
			t.Errorf("%s: Check = %q, want %q", name, got, c.want)
		}
	}
}
