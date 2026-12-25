// Package toolparity checks that a person can do the same things in each place a product offers
// them, or that each difference has a reason: its in-app agent, its MCP tools (connected apps) and
// the app's own screens, by the routes they call.
//
// A product keeps one Row per action and calls CheckAll in a test:
//
//	have := toolparity.Channels{Agent: agentTools, MCP: mcpTools, App: appRoutes}
//	for _, p := range toolparity.CheckAll(rows, have) { t.Error(p) }
//
// A new tool or route then fails the test until it has a row, with its counterparts or the reason
// one is missing. Check compares the agent and MCP alone, so it never sees an action both lack.
package toolparity

import (
	"fmt"
	"slices"
	"strings"
)

// Row is one thing a person can do or have done for them: the in-app agent's tools that do it, the
// MCP tools that do it and the app's routes that do it. Gap says why the agent, MCP or both have no
// tool; when both have none it gives the reason for each. NoApp says why the app has no route. Note explains a row whose sides differ.
//
// App and NoApp are for CheckAll; Check refuses a row that has them.
type Row struct {
	Action     string
	Agent, MCP []string
	Gap, Note  string
	App        []string
	NoApp      string
}

// Channels are all the names a product has on each side: the in-app agent's tools, the MCP tools
// and the app's routes, spelled as the rows spell them ("POST /api/chat"). A side with no names is
// one the product does not have, so no row needs a reason for it.
type Channels struct {
	Agent, MCP, App []string
}

// Check returns one line per problem, sorted, empty when there is none:
//   - an action listed twice, or with no tool
//   - a one-sided row with no Gap; a two-sided row with a Gap (it belongs in Note)
//   - a row naming a tool that is not in agent or mcp
//   - an agent or MCP tool that is in no row
//   - a duplicate name in agent or mcp
//   - a row with App or NoApp, which only CheckAll compares
func Check(rows []Row, agent, mcp []string) []string {
	var ps problems
	ps.repeatedActions(rows)
	for _, r := range rows {
		gap := given(r.Gap)
		switch {
		case len(r.Agent) == 0 && len(r.MCP) == 0:
			ps.add("%q: names no tool", r.Action)
		case len(r.Agent) == 0 || len(r.MCP) == 0:
			if !gap {
				ps.add("%q: has no counterpart and no reason (Gap)", r.Action)
			}
		case gap:
			ps.add("%q: has both sides, so its Gap belongs in Note", r.Action)
		}
		if len(r.App) > 0 || r.NoApp != "" {
			ps.add("%q: has App or NoApp, which only CheckAll compares", r.Action)
		}
	}
	ps.tools(rows, agent, mcp)
	return ps.sorted()
}

// CheckAll is Check with the app's own screens as a third side. It returns one line per problem,
// sorted, empty when there is none:
//   - an action listed twice, or with no tool and no route
//   - a row with no tool on a side have has, and no Gap; a row that lacks no tool and has a Gap (it
//     belongs in Note)
//   - a row with no route when have has some, and no NoApp; a row with a route and a NoApp
//   - a row naming a tool or route that is not in have
//   - a tool or route that is in no row
//   - a duplicate name in one side of have
func CheckAll(rows []Row, have Channels) []string {
	var ps problems
	ps.repeatedActions(rows)
	for _, r := range rows {
		if len(r.Agent)+len(r.MCP)+len(r.App) == 0 {
			ps.add("%q: names no tool and no route", r.Action)
			continue
		}
		var missing []string
		if len(r.Agent) == 0 && len(have.Agent) > 0 {
			missing = append(missing, "no agent tool")
		}
		if len(r.MCP) == 0 && len(have.MCP) > 0 {
			missing = append(missing, "no MCP tool")
		}
		switch gap := given(r.Gap); {
		case len(missing) > 0 && !gap:
			ps.add("%q: has %s, and no reason (Gap)", r.Action, strings.Join(missing, " and "))
		case len(missing) == 0 && gap:
			ps.add("%q: lacks no tool, so its Gap belongs in Note", r.Action)
		}
		switch noApp := given(r.NoApp); {
		case len(r.App) == 0 && len(have.App) > 0 && !noApp:
			ps.add("%q: has no app route, and no reason (NoApp)", r.Action)
		case len(r.App) > 0 && noApp:
			ps.add("%q: has an app route, so its NoApp belongs in Note", r.Action)
		}
	}
	ps.tools(rows, have.Agent, have.MCP)
	ps.side("app route", "add it to the row of its action, or a row with the reason no tool does it",
		rows, have.App, func(r Row) []string { return r.App })
	return ps.sorted()
}

func given(reason string) bool { return strings.TrimSpace(reason) != "" }

type problems []string

func (ps *problems) add(format string, args ...any) { *ps = append(*ps, fmt.Sprintf(format, args...)) }

func (ps problems) sorted() []string {
	slices.Sort(ps)
	return slices.Compact(ps)
}

func (ps *problems) repeatedActions(rows []Row) {
	seen := map[string]bool{}
	for _, r := range rows {
		if seen[r.Action] {
			ps.add("%q: listed twice", r.Action)
		}
		seen[r.Action] = true
	}
}

func (ps *problems) tools(rows []Row, agent, mcp []string) {
	const fix = "add its counterpart, or the reason it has none"
	ps.side("agent tool", fix, rows, agent, func(r Row) []string { return r.Agent })
	ps.side("MCP tool", fix, rows, mcp, func(r Row) []string { return r.MCP })
}

// side compares the names a product has on one side with the names its rows give for it.
func (ps *problems) side(kind, fix string, rows []Row, names []string, of func(Row) []string) {
	listed := map[string]bool{} // name to whether a row gives it
	for _, name := range names {
		if _, twice := listed[name]; twice {
			ps.add("%s %s: listed twice", kind, name)
		}
		listed[name] = false
	}
	for _, r := range rows {
		for _, name := range of(r) {
			if _, ok := listed[name]; !ok {
				ps.add("%q: %s is not an %s", r.Action, name, kind)
				continue
			}
			listed[name] = true
		}
	}
	for name, inRow := range listed {
		if !inRow {
			ps.add("%s %s: is in no row; %s", kind, name, fix)
		}
	}
}
