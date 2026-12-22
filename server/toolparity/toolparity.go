// Package toolparity checks that a product's in-app agent and its MCP tools
// can do the same things for a person, or that each difference has a reason.
//
// A product with both keeps one Row per action and calls Check in a test:
//
//	for _, p := range toolparity.Check(rows, agentTools, mcpTools) { t.Error(p) }
//
// A new tool on either side then fails the test until it has a row, with its
// counterpart or the reason there is none.
package toolparity

import (
	"fmt"
	"slices"
	"strings"
)

// Row is one thing a person can have done for them: the in-app agent's tools that do it, the MCP
// tools that do it and, when either side has none, why (Gap). Note explains a pair whose sides differ.
type Row struct {
	Action     string
	Agent, MCP []string
	Gap, Note  string
}

// Check returns one line per problem, sorted, empty when there is none:
//   - an action listed twice, or with no tool
//   - a one-sided row with no Gap; a two-sided row with a Gap (it belongs in Note)
//   - a row naming a tool that is not in agent or mcp
//   - an agent or MCP tool that is in no row
//   - a duplicate name in agent or mcp
func Check(rows []Row, agent, mcp []string) []string {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	actions := map[string]bool{}
	for _, r := range rows {
		if actions[r.Action] {
			add("%q: listed twice", r.Action)
		}
		actions[r.Action] = true
		gap := strings.TrimSpace(r.Gap) != ""
		switch {
		case len(r.Agent) == 0 && len(r.MCP) == 0:
			add("%q: names no tool", r.Action)
		case len(r.Agent) == 0 || len(r.MCP) == 0:
			if !gap {
				add("%q: has no counterpart and no reason (Gap)", r.Action)
			}
		case gap:
			add("%q: has both sides, so its Gap belongs in Note", r.Action)
		}
	}

	side := func(label string, tools []string, of func(Row) []string) {
		listed := map[string]bool{} // tool to whether a row names it
		for _, name := range tools {
			if _, twice := listed[name]; twice {
				add("%s tool %s: listed twice", label, name)
			}
			listed[name] = false
		}
		for _, r := range rows {
			for _, name := range of(r) {
				if _, ok := listed[name]; !ok {
					add("%q: %s is not an %s tool", r.Action, name, label)
					continue
				}
				listed[name] = true
			}
		}
		for name, inRow := range listed {
			if !inRow {
				add("%s tool %s: is in no row; add its counterpart, or the reason it has none", label, name)
			}
		}
	}
	side("agent", agent, func(r Row) []string { return r.Agent })
	side("MCP", mcp, func(r Row) []string { return r.MCP })

	slices.Sort(problems)
	return slices.Compact(problems)
}
