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
