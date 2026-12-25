package agentchat

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// briefed is what Briefed declares; testdata/briefed.json is its live tools' schemas (bfd-backend dev
// d288cd2, 2026-12-25) without the descriptions and patterns, which Check does not read.
var briefed = Options{MaxMessage: 32000, Fields: []string{
	"send_agent_message.proposals", "send_agent_message.model", "send_agent_message.mailRead",
	"get_agent_chat.openProposals", "get_agent_chat.messages.proposals", "get_agent_chat.model", "get_agent_chat.mailRead",
	"list_agent_chats.chats.mailRead", "update_agent_chat.mailRead",
}}

type obj = map[string]any

func load(t *testing.T) obj {
	t.Helper()
	b, err := os.ReadFile("testdata/briefed.json")
	if err != nil {
		t.Fatal(err)
	}
	var list obj
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatal(err)
	}
	return list
}

func check(t *testing.T, list any, opt Options) []string {
	t.Helper()
	b, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	return Check(b, opt)
}

// at walks keys from a tool: at(list, ToolSend, "inputSchema", "properties").
func at(list obj, tool string, keys ...string) obj {
	for _, v := range list["tools"].([]any) {
		if n := v.(obj); n["name"] == tool {
			for _, k := range keys {
				n = n[k].(obj)
			}
			return n
		}
	}
	panic("no tool " + tool)
}

func change(fields ...string) obj {
	props, required := obj{}, []any{}
	for _, f := range fields {
		props[f] = obj{"type": "string"}
		required = append(required, f)
	}
	return obj{"type": "array", "items": obj{"type": "object", "properties": props, "required": required}}
}

func TestBriefedPasses(t *testing.T) {
	list := load(t)
	for name, l := range map[string]any{"tools/list result": list, "tools array": list["tools"]} {
		if got := check(t, l, briefed); len(got) > 0 {
			t.Errorf("%s: %s", name, strings.Join(got, "\n"))
		}
	}
}

// TestChangesPass is Tutored's plan: held changes in place of cards, its own limit, no model.
func TestChangesPass(t *testing.T) {
	list := load(t)
	send, get := at(list, ToolSend, "outputSchema", "properties"), at(list, ToolGet, "outputSchema", "properties")
	for _, f := range []string{"proposals", "model", "mailRead"} {
		delete(send, f)
	}
	for _, f := range []string{"openProposals", "model", "mailRead"} {
		delete(get, f)
	}
	delete(at(list, ToolGet, "outputSchema", "properties", "messages", "items", "properties"), "proposals")
	delete(at(list, ToolList, "outputSchema", "properties", "chats", "items", "properties"), "mailRead")
	delete(at(list, ToolUpdate, "outputSchema", "properties"), "mailRead")
	send["changes"] = change("changeId", "approveUrl", "expiresAt")
	at(list, ToolSend, "inputSchema", "properties", "message")["maxLength"] = 8000
	if got := check(t, list, Options{MaxMessage: 8000, Fields: []string{"send_agent_message.changes"}}); len(got) > 0 {
		t.Error(strings.Join(got, "\n"))
	}
}

func TestProblems(t *testing.T) {
	with := func(fields ...string) Options {
		return Options{MaxMessage: briefed.MaxMessage, Fields: append(slices.Clone(briefed.Fields), fields...)}
	}
	for name, c := range map[string]struct {
		edit func(list obj)
		opt  Options
		want []string
	}{
		"a tool missing": {func(l obj) {
			l["tools"] = slices.DeleteFunc(l["tools"].([]any), func(v any) bool { return v.(obj)["name"] == ToolUpdate })
		}, Options{MaxMessage: 32000, Fields: briefed.Fields[:8]},
			[]string{"update_agent_chat: in the tool list 0 times, want once"}},
		"a tool twice": {func(l obj) { l["tools"] = append(l["tools"].([]any), at(l, ToolList)) }, Options{MaxMessage: 32000, Fields: slices.Delete(slices.Clone(briefed.Fields), 7, 8)},
			[]string{"list_agent_chats: in the tool list 2 times, want once"}},
		"an argument renamed": {func(l obj) {
			p := at(l, ToolGet, "inputSchema", "properties")
			p["chat_id"] = p["chatId"]
			delete(p, "chatId")
		}, briefed, []string{
			"get_agent_chat: argument chatId: missing",
			"get_agent_chat: argument chat_id: not in the contract",
		}},
		"an argument's type, limits and need": {func(l obj) {
			s := at(l, ToolList, "inputSchema")
			s["required"] = []any{"offset"}
			p := s["properties"].(obj)
			p["limit"] = obj{"type": "number", "minimum": 0, "default": 50}
			p["archived"].(obj)["default"] = true
		}, briefed, []string{
			"list_agent_chats: argument archived: default is true, want false",
			"list_agent_chats: argument limit: default is 50, want 20",
			"list_agent_chats: argument limit: has no maximum, want 100",
			"list_agent_chats: argument limit: minimum is 0, want 1",
			"list_agent_chats: argument limit: type is number, want integer",
			"list_agent_chats: argument offset: required is true, want false",
		}},
		"a needed argument left optional, and one with a default": {func(l obj) {
			s := at(l, ToolSend, "inputSchema")
			delete(s, "required")
			s["properties"].(obj)["message"].(obj)["default"] = "hi"
		}, briefed, []string{
			"send_agent_message: argument message: has the default hi, want none",
			"send_agent_message: argument message: required is false, want true",
		}},
		"another longest message": {func(obj) {}, Options{MaxMessage: 8000, Fields: briefed.Fields},
			[]string{"send_agent_message: argument message: maxLength is 32000, want 8000"}},
		"no longest message": {func(obj) {}, Options{Fields: briefed.Fields}, []string{
			"Options.MaxMessage: set the longest message the product takes",
			"send_agent_message: argument message: maxLength is 32000, want 0",
		}},
		"a required answer field gone, one optional, one of another type": {func(l obj) {
			s := at(l, ToolSend, "outputSchema")
			s["required"] = []any{"chatId", "reply", "finished"}
			delete(s["properties"].(obj), "reply")
			s["properties"].(obj)["finished"] = obj{"type": []any{"boolean", "null"}}
		}, briefed, []string{
			"send_agent_message: answer field finished: type is boolean or null, want boolean",
			"send_agent_message: answer field reply: missing",
			"send_agent_message: answer field url: is not required",
		}},
		"no type": {func(l obj) { at(l, ToolList, "outputSchema", "properties")["total"] = true }, briefed,
			[]string{"list_agent_chats: answer field total: has no type number"}},
		"a field deep in a list gone": {func(l obj) {
			delete(at(l, ToolList, "outputSchema", "properties", "chats", "items", "properties"), "pinned")
		}, briefed, []string{"list_agent_chats: answer field chats.pinned: missing"}},
		"a list with no items schema": {func(l obj) { delete(at(l, ToolSend, "outputSchema", "properties", "proposals"), "items") }, briefed, []string{
			"send_agent_message: answer field proposals.kind: missing",
			"send_agent_message: answer field proposals.summary: missing",
		}},
		"changes of the wrong shape": {func(l obj) {
			at(l, ToolSend, "outputSchema", "properties")["changes"] = change("id", "approveUrl", "expiresAt")
		}, with("send_agent_message.changes"), []string{
			`send_agent_message: answer field changes.changeId: missing`,
			`send_agent_message: answer field changes.id: not required by the contract; add "send_agent_message.changes.id" to Options.Fields`,
		}},
		"a field the product did not list": {func(l obj) { at(l, ToolGet, "outputSchema", "properties")["cost"] = obj{"type": "number"} }, briefed,
			[]string{`get_agent_chat: answer field cost: not required by the contract; add "get_agent_chat.cost" to Options.Fields`}},
		"a listed field that is not there, and one that is required": {func(obj) {}, with("send_agent_message.changes", "send_agent_message.reply"), []string{
			"Options.Fields: send_agent_message.changes: no such field beside the required ones",
			"Options.Fields: send_agent_message.reply: no such field beside the required ones",
		}},
		"no answer schema": {func(l obj) { delete(at(l, ToolUpdate), "outputSchema") }, Options{MaxMessage: 32000, Fields: briefed.Fields[:8]},
			[]string{"update_agent_chat: has no outputSchema, so its answer can't be checked"}},
	} {
		list := load(t)
		c.edit(list)
		if got := check(t, list, c.opt); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
}

func TestNotAToolList(t *testing.T) {
	for _, in := range []string{"", "null", "{}", `{"tools":null}`, `"tools"`} {
		if got := Check([]byte(in), briefed); len(got) != 1 || !strings.HasPrefix(got[0], "tool list: ") {
			t.Errorf("Check(%q) = %q", in, got)
		}
	}
}
