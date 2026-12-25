package agentchat

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Options is what a product decides about the four tools.
type Options struct {
	// MaxMessage is the longest message send_agent_message takes, in characters.
	MaxMessage int
	// Fields are the answer fields the product has beside the required ones, each with its tool and
	// path: the contract's optional fields ("send_agent_message.changes",
	// "get_agent_chat.messages.proposals") and the product's own ("list_agent_chats.chats.mailRead").
	// Check wants every one of them, and no other.
	Fields []string
}

// Check holds a product's tools to the contract. toolList is the product's whole tool list, as
// MCP's tools/list gives it: the result object, or its tools array. The schemas are written out in
// full, with no $ref. Each tool has an outputSchema, so the product also answers with
// structuredContent.
//
// It returns one line per problem, sorted, empty when there is none. Descriptions, annotations and
// patterns are the product's own and are not read.
func Check(toolList []byte, opt Options) []string {
	tools, err := parseTools(toolList)
	if err != nil {
		return []string{"tool list: " + err.Error()}
	}
	c := &checker{listed: map[string]bool{}}
	for _, f := range opt.Fields {
		c.listed[f] = false
	}
	if opt.MaxMessage < 1 {
		c.add("Options.MaxMessage: set the longest message the product takes")
	}
	for _, want := range contract(opt.MaxMessage) {
		var found []map[string]any
		for _, t := range tools {
			if t["name"] == want.name {
				found = append(found, t)
			}
		}
		if len(found) != 1 {
			c.add("%s: in the tool list %d times, want once", want.name, len(found))
			continue
		}
		c.args(want, found[0])
		c.answer(want, found[0])
	}
	for f, seen := range c.listed {
		if !seen {
			c.add("Options.Fields: %s: no such field beside the required ones", f)
		}
	}
	slices.Sort(c.problems)
	return c.problems
}

func parseTools(b []byte) ([]map[string]any, error) {
	var tools []map[string]any
	if json.Unmarshal(b, &tools) == nil && tools != nil {
		return tools, nil
	}
	var result struct {
		Tools []map[string]any `json:"tools"`
	}
	if err := json.Unmarshal(b, &result); err != nil {
		return nil, err
	}
	if result.Tools == nil {
		return nil, fmt.Errorf("has no tools array")
	}
	return result.Tools, nil
}

type checker struct {
	problems []string
	listed   map[string]bool // Options.Fields, to whether an answer has it
}

func (c *checker) add(format string, args ...any) {
	c.problems = append(c.problems, fmt.Sprintf(format, args...))
}

func (c *checker) args(want tool, got map[string]any) {
	schema, _ := got["inputSchema"].(map[string]any)
	props, required := object(schema)
	known := map[string]bool{}
	for _, f := range want.args {
		known[f.name] = true
		where := want.name + ": argument " + f.name
		node, ok := props[f.name]
		if !ok {
			c.add("%s: missing", where)
			continue
		}
		if required[f.name] == f.optional {
			c.add("%s: required is %t, want %t", where, required[f.name], !f.optional)
		}
		c.kind(where, f, node)
		for keyword, limit := range f.limits {
			if said, ok := keywordOf(node, keyword); !ok {
				c.add("%s: has no %s, want %v", where, keyword, limit)
			} else if said != limit {
				c.add("%s: %s is %v, want %v", where, keyword, said, limit)
			}
		}
		if said, ok := keywordOf(node, "default"); ok && said != f.def {
			if f.def == nil {
				c.add("%s: has the default %v, want none", where, said)
			} else {
				c.add("%s: default is %v, want %v", where, said, f.def)
			}
		}
	}
	for name := range props {
		if !known[name] {
			c.add("%s: argument %s: not in the contract", want.name, name)
		}
	}
}

func (c *checker) answer(want tool, got map[string]any) {
	schema, ok := got["outputSchema"].(map[string]any)
	if !ok {
		c.add("%s: has no outputSchema, so its answer can't be checked", want.name)
		return
	}
	c.fields(want.name, "", want.answer, schema)
}

// fields checks an answer object. path is where it is in the tool's answer: "" or "messages.".
func (c *checker) fields(tool, path string, want []field, schema map[string]any) {
	props, required := object(schema)
	known := map[string]bool{}
	for _, f := range want {
		known[f.name] = true
		where := tool + ": answer field " + path + f.name
		node, ok := props[f.name]
		if !ok {
			if !f.optional {
				c.add("%s: missing", where)
			}
			continue
		}
		if f.optional {
			c.own(tool, path+f.name)
		} else if !required[f.name] {
			c.add("%s: is not required", where)
		}
		if !c.kind(where, f, node) || f.fields == nil {
			continue
		}
		inner, _ := node.(map[string]any)
		if f.kind == "array" {
			inner, _ = inner["items"].(map[string]any)
		}
		c.fields(tool, path+f.name+".", f.fields, inner)
	}
	for name := range props {
		if !known[name] {
			c.own(tool, path+name)
		}
	}
}

// own marks a field beside the required ones as seen; one the product did not list is a problem.
func (c *checker) own(tool, path string) {
	name := tool + "." + path
	if _, ok := c.listed[name]; !ok {
		c.add("%s: answer field %s: not required by the contract; add %q to Options.Fields", tool, path, name)
		return
	}
	c.listed[name] = true
}

// kind checks the type, and says whether it is right.
func (c *checker) kind(where string, f field, node any) bool {
	var types []string
	said, _ := keywordOf(node, "type")
	switch said := said.(type) {
	case string:
		types = []string{said}
	case []any:
		for _, t := range said {
			types = append(types, fmt.Sprint(t))
		}
	}
	right := false
	for _, t := range types {
		switch {
		case t == f.kind, f.kind == "number" && t == "integer":
			right = true
		case t == "null" && f.nullable:
		default:
			c.add("%s: type is %s, want %s", where, strings.Join(types, " or "), f.kind)
			return false
		}
	}
	if !right {
		c.add("%s: has no type %s", where, f.kind)
	}
	return right
}

// object is an object schema's properties and the names of the required ones.
func object(schema map[string]any) (props map[string]any, required map[string]bool) {
	props, _ = schema["properties"].(map[string]any)
	required = map[string]bool{}
	list, _ := schema["required"].([]any)
	for _, name := range list {
		if s, ok := name.(string); ok {
			required[s] = true
		}
	}
	return props, required
}

func keywordOf(node any, keyword string) (any, bool) {
	schema, _ := node.(map[string]any)
	v, ok := schema[keyword]
	return v, ok
}
