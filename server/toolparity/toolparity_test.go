package toolparity

import (
	"slices"
	"testing"
)

func TestCheck(t *testing.T) {
	read := Row{Action: "Read a note", Agent: []string{"readNote"}, MCP: []string{"get_note"}}
	for name, c := range map[string]struct {
		rows       []Row
		agent, mcp []string
		want       []string
	}{
		"clean": {
			[]Row{
				read,
				{Action: "List notes", Agent: []string{"readNote"}, MCP: []string{"list_notes"}, Note: "One agent tool does both."},
				{Action: "Ask the person", Agent: []string{"askUser"}, Gap: "An MCP client asks in its own chat."},
				{Action: "Read what's new", MCP: []string{"whats_new"}, Gap: "The app shows its own."},
			},
			[]string{"readNote", "askUser"}, []string{"get_note", "list_notes", "whats_new"}, nil,
		},
		"nothing": {nil, nil, nil, nil},
		"action listed twice": {[]Row{read, read}, []string{"readNote"}, []string{"get_note"},
			[]string{`"Read a note": listed twice`}},
		"no tool": {[]Row{{Action: "Dream", Gap: "why not"}}, nil, nil,
			[]string{`"Dream": names no tool`}},
		"one side, no reason": {[]Row{{Action: "Ask", Agent: []string{"askUser"}, Gap: "  "}}, []string{"askUser"}, nil,
			[]string{`"Ask": has no counterpart and no reason (Gap)`}},
		"both sides with a gap": {[]Row{{Action: "Read", Agent: []string{"readNote"}, MCP: []string{"get_note"}, Gap: "x"}},
			[]string{"readNote"}, []string{"get_note"},
			[]string{`"Read": has both sides, so its Gap belongs in Note`}},
		"names no such tool": {[]Row{read}, nil, nil, []string{
			`"Read a note": get_note is not an MCP tool`,
			`"Read a note": readNote is not an agent tool`,
		}},
		"in no row": {nil, []string{"readNote"}, []string{"get_note"}, []string{
			"MCP tool get_note: is in no row; add its counterpart, or the reason it has none",
			"agent tool readNote: is in no row; add its counterpart, or the reason it has none",
		}},
		"the sides are apart": {[]Row{{Action: "Read", Agent: []string{"get_note"}, Gap: "x"}}, []string{"get_note"}, []string{"get_note"},
			[]string{"MCP tool get_note: is in no row; add its counterpart, or the reason it has none"}},
		"duplicate names": {[]Row{read}, []string{"readNote", "readNote"}, []string{"get_note", "get_note", "get_note"}, []string{
			"MCP tool get_note: listed twice",
			"agent tool readNote: listed twice",
		}},
	} {
		if got := Check(c.rows, c.agent, c.mcp); !slices.Equal(got, c.want) {
			t.Errorf("%s: Check =\n%q\nwant\n%q", name, got, c.want)
		}
	}
}

func TestCheckRefusesAppRows(t *testing.T) {
	rows := []Row{
		{Action: "Read", Agent: []string{"readNote"}, MCP: []string{"get_note"}, App: []string{"GET /api/notes/:id"}},
		{Action: "Find", Agent: []string{"readNote"}, MCP: []string{"get_note"}, NoApp: "each list has its own search"},
	}
	want := []string{
		`"Find": has App or NoApp, which only CheckAll compares`,
		`"Read": has App or NoApp, which only CheckAll compares`,
	}
	if got := Check(rows, []string{"readNote"}, []string{"get_note"}); !slices.Equal(got, want) {
		t.Errorf("Check =\n%q\nwant\n%q", got, want)
	}
}

func TestCheckAll(t *testing.T) {
	have := Channels{Agent: []string{"readNote"}, MCP: []string{"get_note"}, App: []string{"GET /api/notes/:id"}}
	read := Row{Action: "Read a note", Agent: have.Agent, MCP: have.MCP, App: have.App}
	with := func(change func(*Row)) []Row {
		r := read
		change(&r)
		return []Row{r}
	}
	for name, c := range map[string]struct {
		rows []Row
		have Channels
		want []string
	}{
		"clean": {
			[]Row{
				read,
				{Action: "Search", Agent: []string{"search"}, MCP: []string{"search_notes"}, NoApp: "Each list has its own search."},
				{Action: "Ask the person", Agent: []string{"askUser"}, Gap: "An MCP client asks in its own chat.", NoApp: "It is the agent's question."},
				{Action: "Star a note", MCP: []string{"star_note"}, App: []string{"PUT /api/notes/:id/star"}, Gap: "Missing in the agent: DEF-1."},
				{Action: "Sign in", App: []string{"POST /api/login", "POST /api/logout"}, Gap: "The person's own step."},
			},
			Channels{
				Agent: []string{"readNote", "search", "askUser"},
				MCP:   []string{"get_note", "search_notes", "star_note"},
				App:   []string{"GET /api/notes/:id", "PUT /api/notes/:id/star", "POST /api/login", "POST /api/logout"},
			}, nil,
		},
		"nothing": {nil, Channels{}, nil},
		"no in-app agent": {
			[]Row{
				{Action: "Read a note", MCP: have.MCP, App: have.App},
				{Action: "Sign in", App: []string{"POST /api/login"}, Gap: "The person's own step."},
			},
			Channels{MCP: have.MCP, App: []string{"GET /api/notes/:id", "POST /api/login"}}, nil,
		},
		"no MCP":         {[]Row{{Action: "Read a note", Agent: have.Agent, App: have.App}}, Channels{Agent: have.Agent, App: have.App}, nil},
		"no app screens": {[]Row{{Action: "Read a note", Agent: have.Agent, MCP: have.MCP}}, Channels{Agent: have.Agent, MCP: have.MCP}, nil},
		"no in-app agent, but a row names its tool": {[]Row{read}, Channels{MCP: have.MCP, App: have.App},
			[]string{`"Read a note": readNote is not an agent tool`}},
		// What Check cannot see: an action of the app that neither the agent nor MCP has.
		"a route no tool does": {[]Row{read}, Channels{have.Agent, have.MCP, []string{"GET /api/notes/:id", "POST /api/chat"}},
			[]string{"app route POST /api/chat: is in no row; add it to the row of its action, or a row with the reason no tool does it"}},
		"only a route, no reason": {[]Row{read, {Action: "Chat", App: have.App}}, have,
			[]string{`"Chat": has no agent tool and no MCP tool, and no reason (Gap)`}},
		"no MCP tool, no reason": {[]Row{read, {Action: "Chat", Agent: have.Agent, App: have.App, Gap: " "}}, have,
			[]string{`"Chat": has no MCP tool, and no reason (Gap)`}},
		"a Gap does not excuse the missing route": {[]Row{read, {Action: "Star", MCP: have.MCP, Gap: "Missing in the agent: DEF-1."}}, have,
			[]string{`"Star": has no app route, and no reason (NoApp)`}},
		"a Gap with nothing missing": {with(func(r *Row) { r.Gap = "x" }), have,
			[]string{`"Read a note": lacks no tool, so its Gap belongs in Note`}},
		"a NoApp with a route": {with(func(r *Row) { r.NoApp = "x" }), have,
			[]string{`"Read a note": has an app route, so its NoApp belongs in Note`}},
		"names nothing": {[]Row{read, {Action: "Dream", Gap: "x", NoApp: "x"}}, have,
			[]string{`"Dream": names no tool and no route`}},
		"no such route": {with(func(r *Row) { r.App = []string{"GET /api/notes/:id", "GET /api/gone"} }), have,
			[]string{`"Read a note": GET /api/gone is not an app route`}},
		"action and names listed twice": {[]Row{read, read},
			Channels{have.Agent, have.MCP, []string{"GET /api/notes/:id", "GET /api/notes/:id"}},
			[]string{`"Read a note": listed twice`, "app route GET /api/notes/:id: listed twice"}},
	} {
		if got := CheckAll(c.rows, c.have); !slices.Equal(got, c.want) {
			t.Errorf("%s: CheckAll =\n%q\nwant\n%q", name, got, c.want)
		}
	}
}
