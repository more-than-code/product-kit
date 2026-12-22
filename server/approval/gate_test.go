package approval

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
)

func TestNames(t *testing.T) {
	// Assistants of every product rely on these two (Joe, 2026-12-22).
	if CodeApprovalRequired != "approval_required" || ToolGetChange != "get_change" {
		t.Fatalf("names are %q and %q", CodeApprovalRequired, ToolGetChange)
	}
}

func TestSettings(t *testing.T) {
	defaults := Settings{Edits: true, Deletes: true, Creates: false}
	for name, c := range map[string]struct{ got, want Settings }{
		"defaults":             {Defaults(), defaults},
		"merge nothing":        {Merge(nil), defaults},
		"merge":                {Merge(map[string]bool{"edits": false, "nonsense": false}), Settings{Edits: false, Deletes: true, Creates: false}},
		"with":                 {defaults.With(map[string]bool{"creates": true, "Deletes": false}), Settings{Edits: true, Deletes: true, Creates: true}},
		"with on nil settings": {Settings(nil).With(map[string]bool{"edits": false}), Settings{Edits: false}},
	} {
		if !maps.Equal(c.got, c.want) {
			t.Errorf("%s = %v, want %v", name, c.got, c.want)
		}
	}
	if !maps.Equal(defaults, Defaults()) {
		t.Error("With changed the settings it was called on")
	}
}

func TestWaits(t *testing.T) {
	s := Settings{Edits: false, Deletes: true, "nonsense": false}
	for k, want := range map[Kind]bool{Edits: false, Deletes: true, Creates: true, "nonsense": true, "": true} {
		if got := s.Waits(k); got != want {
			t.Errorf("Waits(%q) = %v, want %v", k, got, want)
		}
	}
}

func TestDecide(t *testing.T) {
	g := Gate{
		Gated:    map[string]Kind{"update_note": Edits, "delete_note": Deletes, "save_page": Edits, "both": Deletes},
		NotGated: map[string]string{"send_message": "changes no record", "both": "wrongly listed twice"},
		KindOf: func(tool string, args json.RawMessage) Kind {
			if tool != "save_page" {
				return ""
			}
			var a struct{ Base, Kind string }
			_ = json.Unmarshal(args, &a)
			if a.Kind != "" {
				return Kind(a.Kind)
			}
			if a.Base == "" {
				return Creates
			}
			return ""
		},
	}
	off := Settings{Edits: false, Deletes: false, Creates: false}
	for name, c := range map[string]struct {
		s        Settings
		tool     string
		readOnly bool
		args     string
		kind     Kind
		held     bool
	}{
		"read-only":                         {Defaults(), "get_note", true, `{}`, "", false},
		"gated, wrongly marked read-only":   {Defaults(), "delete_note", true, `{}`, Deletes, true},
		"not gated":                         {Defaults(), "send_message", false, `{}`, "", false},
		"gated, waits":                      {Defaults(), "update_note", false, `{}`, Edits, true},
		"gated, switched off":               {off, "delete_note", false, `{}`, Deletes, false},
		"in neither list":                   {Defaults(), "new_tool", false, `{}`, Edits, true},
		"in neither list, all switched off": {off, "new_tool", false, `{}`, Edits, true},
		"in both lists":                     {Defaults(), "both", false, `{}`, Deletes, true},
		"KindOf":                            {Defaults(), "save_page", false, `{}`, Creates, false},
		"KindOf answers nothing":            {Defaults(), "save_page", false, `{"base":"1"}`, Edits, true},
		"KindOf answers no known kind":      {Defaults(), "save_page", false, `{"kind":"harmless"}`, Edits, true},
	} {
		kind, held := g.Decide(c.s, c.tool, c.readOnly, json.RawMessage(c.args))
		if kind != c.kind || held != c.held {
			t.Errorf("%s: Decide = %q, %v, want %q, %v", name, kind, held, c.kind, c.held)
		}
	}
}

func TestCheck(t *testing.T) {
	read := ToolInfo{Name: "get_note", ReadOnly: true}
	edit := ToolInfo{Name: "update_note"}
	del := ToolInfo{Name: "delete_note", Destructive: true}
	send := ToolInfo{Name: "send_message"}
	gated := map[string]Kind{"update_note": Edits, "delete_note": Deletes}
	excused := map[string]string{"send_message": "changes no record"}
	all := []ToolInfo{read, edit, del, send}

	for name, c := range map[string]struct {
		g     Gate
		tools []ToolInfo
		want  []string
	}{
		"clean": {Gate{Gated: gated, NotGated: excused}, all, nil},
		"in neither list": {Gate{Gated: gated}, all,
			[]string{"send_message: writes but is in neither Gated nor NotGated"}},
		"read-only in a list": {Gate{Gated: map[string]Kind{"get_note": Edits}}, []ToolInfo{read},
			[]string{"get_note: is read-only, so it belongs in neither Gated nor NotGated"}},
		"read-only excused": {Gate{NotGated: map[string]string{"get_note": "reads"}}, []ToolInfo{read},
			[]string{"get_note: is read-only, so it belongs in neither Gated nor NotGated"}},
		"in both": {Gate{Gated: map[string]Kind{"send_message": Edits}, NotGated: excused}, []ToolInfo{send},
			[]string{"send_message: is in both Gated and NotGated"}},
		"delete not destructive": {Gate{Gated: map[string]Kind{"delete_note": Deletes}}, []ToolInfo{{Name: "delete_note"}},
			[]string{"delete_note: deletes but is not marked destructive"}},
		"not a tool": {Gate{Gated: gated, NotGated: excused}, nil, []string{
			"delete_note: is in Gated but is not a tool",
			"send_message: is in NotGated but is not a tool",
			"update_note: is in Gated but is not a tool",
		}},
		"no reason": {Gate{NotGated: map[string]string{"send_message": " \t"}}, []ToolInfo{send},
			[]string{"send_message: is in NotGated without a reason"}},
		"unknown kind": {Gate{Gated: map[string]Kind{"update_note": "edit"}}, []ToolInfo{edit},
			[]string{`update_note: has the unknown kind "edit"`}},
		"duplicate": {Gate{Gated: gated}, []ToolInfo{edit, del, edit, edit},
			[]string{"update_note: listed twice in tools"}},
	} {
		if got := c.g.Check(c.tools); !slices.Equal(got, c.want) {
			t.Errorf("%s: Check = %q, want %q", name, got, c.want)
		}
	}
}
