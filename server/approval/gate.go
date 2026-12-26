package approval

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Gate is a product's list of write tools.
type Gate struct {
	// Gated is every tool that changes the person's records, with its kind.
	Gated map[string]Kind
	// NotGated is every tool that is not read-only and takes no approval, with the reason.
	NotGated map[string]string
	// KindOf, when set, may give a different kind for one call of a tool in Gated (a save that only
	// creates when it names no earlier version). A value that is not one of Kinds is ignored. args
	// are the assistant's, and Creates does not wait by default: the tool's own code must refuse a
	// call that would do more than the kind given here (a create of a record that already exists).
	KindOf func(tool string, args json.RawMessage) Kind
	// Always is every tool in Gated that waits whatever the person chose, with the reason: it shares,
	// publishes, sends something outside the product or spends money. Deletes need no entry with
	// DecideFor, which always holds them.
	Always map[string]string
	// Area is the area of the product each edit tool changes, for DecideFor. The keys are the
	// product's own ("library"), stored in Choices and never shown.
	Area map[string]string
}

func (g Gate) always(tool string) bool {
	_, ok := g.Always[tool]
	return ok
}

// Decide says whether a call is held. readOnly is the tool's own read-only mark.
//   - a tool in Gated: its kind, and s.Waits(kind), whatever readOnly and NotGated say
//   - a tool in Always: held, whatever s says
//   - else a read-only tool, or one in NotGated: ("", false)
//   - a tool that is not read-only and in neither list: (Edits, true), whatever s says (fail closed)
//
// Check reports a tool in both lists, and a listed tool that is marked read-only.
func (g Gate) Decide(s Settings, tool string, readOnly bool, args json.RawMessage) (Kind, bool) {
	if kind, ok := g.Gated[tool]; ok {
		if g.KindOf != nil {
			if k := g.KindOf(tool, args); k.known() {
				kind = k
			}
		}
		return kind, g.always(tool) || s.Waits(kind)
	}
	if g.always(tool) {
		return Edits, true
	}
	if _, ok := g.NotGated[tool]; ok || readOnly {
		return "", false
	}
	return Edits, true
}

// ToolInfo is one tool as the product lists it to assistants.
type ToolInfo struct {
	Name                  string
	ReadOnly, Destructive bool
}

// Check is the write check, for a product's test: every tool that writes is gated, or excused with a
// reason. It returns one line per problem, sorted, empty when there is none:
//   - a tool that is not read-only and in neither Gated nor NotGated
//   - a read-only tool in Gated or NotGated
//   - a tool in both lists
//   - a Deletes tool that is not Destructive
//   - a name in Gated or NotGated that is not in tools
//   - a NotGated reason that is empty or only spaces
//   - a Gated kind that is not one of Kinds
//   - a duplicate name in tools
//   - an Always tool that is not in Gated, or an Always reason that is empty or only spaces
//   - once Area is used: an Edits tool that is in neither Area nor Always, an Area tool that is not in
//     Gated, and an area that is empty or named like one of Kinds
func (g Gate) Check(tools []ToolInfo) []string {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	count := map[string]int{}
	for _, t := range tools {
		count[t.Name]++
		if count[t.Name] == 2 {
			add("%s: listed twice in tools", t.Name)
		}
		kind, gated := g.Gated[t.Name]
		_, excused := g.NotGated[t.Name]
		if !t.ReadOnly && !gated && !excused {
			add("%s: writes but is in neither Gated nor NotGated", t.Name)
		}
		if t.ReadOnly && (gated || excused) {
			add("%s: is read-only, so it belongs in neither Gated nor NotGated", t.Name)
		}
		if gated && kind == Deletes && !t.Destructive {
			add("%s: deletes but is not marked destructive", t.Name)
		}
	}
	for name, kind := range g.Gated {
		if _, both := g.NotGated[name]; both {
			add("%s: is in both Gated and NotGated", name)
		}
		if count[name] == 0 {
			add("%s: is in Gated but is not a tool", name)
		}
		if !kind.known() {
			add("%s: has the unknown kind %q", name, kind)
		}
	}
	for name, reason := range g.NotGated {
		if count[name] == 0 {
			add("%s: is in NotGated but is not a tool", name)
		}
		if strings.TrimSpace(reason) == "" {
			add("%s: is in NotGated without a reason", name)
		}
	}
	for name, reason := range g.Always {
		if _, gated := g.Gated[name]; !gated {
			add("%s: is in Always but not in Gated", name)
		}
		if strings.TrimSpace(reason) == "" {
			add("%s: is in Always without a reason", name)
		}
	}
	if len(g.Area) > 0 {
		for name, kind := range g.Gated {
			if _, ok := g.Area[name]; !ok && kind == Edits && !g.always(name) {
				add("%s: edits but is in neither Area nor Always", name)
			}
		}
	}
	for name, area := range g.Area {
		if _, gated := g.Gated[name]; !gated {
			add("%s: is in Area but not in Gated", name)
		}
		if strings.TrimSpace(area) == "" || Kind(area).known() {
			add("%s: has the area %q, which is empty or the name of a kind", name, area)
		}
	}
	slices.Sort(problems)
	return slices.Compact(problems)
}
