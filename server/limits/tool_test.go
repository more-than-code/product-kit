package limits_test

import (
	"encoding/json"
	"testing"

	"github.com/more-than-code/product-kit/server/limits"
)

func TestWarning(t *testing.T) {
	c := config()
	c.Across = "all your organizations together"
	l := must(t, c)
	for _, c := range []struct {
		name, by, code string
		used, add      int64
		want           string
	}{
		{"under", "ann", "projects", 14, 1, ""},
		{"crosses 80 percent", "ann", "projects", 15, 1, "80 % of the limit of projects, all your organizations together is used now; to make room, delete one first"},
		{"near already", "ann", "projects", 16, 1, ""},
		{"takes the last", "ann", "projects", 19, 1, "this reached the limit of projects, all your organizations together; to add more, delete one first"},
		{"over both at once", "ann", "projects", 0, 20, "this reached the limit of projects, all your organizations together; to add more, delete one first"},
		{"a member adds it", "bob", "projects", 15, 1, ""},
		{"a daily limit", "ann", "records", 79, 1, ""},
	} {
		got, err := l.Check(limits.Request{Account: "ann", By: c.by, Code: c.code, Add: c.add}, c.used)
		if err != nil || got.Warning() != c.want {
			t.Errorf("%s: %q, %v, want %q", c.name, got.Warning(), err, c.want)
		}
	}
	if w := (limits.Added{}).Warning(); w != "" {
		t.Errorf("no limit: %q", w)
	}
}

// The schema names exactly the fields an Answer has.
func TestToolSchemas(t *testing.T) {
	if limits.ToolGetLimits != "get_limits" {
		t.Errorf("the tool is %q", limits.ToolGetLimits)
	}
	var in map[string]any
	if err := json.Unmarshal(limits.ToolInput(), &in); err != nil || in["type"] != "object" {
		t.Errorf("input schema: %v", err)
	}
	type schema struct {
		Properties map[string]struct {
			Items struct {
				Properties map[string]any
				Required   []string
			}
		}
	}
	var out schema
	if err := json.Unmarshal(limits.ToolOutput(), &out); err != nil {
		t.Fatal(err)
	}
	use, err := must(t, config()).Summary(t.Context(), counts(1, 1, 1), "ann", limits.Allowance{})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(limits.Answer{Limits: use, Server: use})
	var answer map[string][]map[string]any
	if err := json.Unmarshal(b, &answer); err != nil || len(answer) != 2 || len(out.Properties) != 2 {
		t.Fatalf("answer %s, %v", b, err)
	}
	for part, rows := range answer {
		items := out.Properties[part].Items
		if len(rows[0]) != len(items.Properties) {
			t.Errorf("%s: the answer has %d fields, the schema %d", part, len(rows[0]), len(items.Properties))
		}
		for k := range rows[0] {
			if items.Properties[k] == nil {
				t.Errorf("%s: the schema has no %q", part, k)
			}
		}
		for _, k := range items.Required {
			if _, ok := rows[1][k]; !ok { // a limit that is not daily
				t.Errorf("%s: the answer lacks %q", part, k)
			}
		}
	}
	b, _ = json.Marshal(limits.Answer{Limits: use})
	var person map[string]any
	if err := json.Unmarshal(b, &person); err != nil || len(person) != 1 || person["limits"] == nil {
		t.Errorf("a person who is no operator gets %s", b)
	}
}
