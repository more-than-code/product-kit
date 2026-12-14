package jsjson

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"testing"
)

// TestNode compares Parse, Marshal, MarshalIndent and Number with what Node wrote for the same
// inputs (testdata/node.json, from testdata/gen.mjs).
func TestNode(t *testing.T) {
	b, err := os.ReadFile("testdata/node.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Cases []struct {
			Input, Compact, Indent2, IndentTab string
		}
		Numbers []struct{ In, Out string }
	}
	if err := json.Unmarshal(b, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.Cases) == 0 || len(golden.Numbers) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range golden.Cases {
		v, err := Parse([]byte(c.Input))
		if err != nil {
			t.Errorf("Parse(%s): %v", c.Input, err)
			continue
		}
		for indent, want := range map[string]string{"": c.Compact, "  ": c.Indent2, "\t": c.IndentTab} {
			got, err := MarshalIndent(v, indent)
			if err != nil {
				t.Errorf("MarshalIndent(%s, %q): %v", c.Input, indent, err)
			} else if string(got) != want {
				t.Errorf("MarshalIndent(%s, %q)\n got  %s\n want %s", c.Input, indent, got, want)
			}
		}
	}
	for _, n := range golden.Numbers {
		v, err := Parse([]byte(n.In))
		if err != nil {
			t.Fatal(err)
		}
		if got := Number(v.(float64)); got != n.Out {
			t.Errorf("Number(%s) = %s, want %s", n.In, got, n.Out)
		}
	}
}

func TestObjectOrder(t *testing.T) {
	o := NewObject("b", 1, "a", 2)
	o.Set("10", 3).Set("2", 4).Set("b", 5)
	if got, want := o.Keys(), []string{"2", "10", "b", "a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Keys = %v, want %v", got, want)
	}
	if v, ok := o.Get("b"); !ok || v != 5 {
		t.Errorf("Get(b) = %v %v", v, ok)
	}
	o.Delete("10")
	o.Delete("missing")
	if got := string(MustMarshal(o)); got != `{"2":4,"b":5,"a":2}` {
		t.Errorf("after Delete: %s", got)
	}
	var none *Object
	if none.Len() != 0 || none.Has("x") || none.Value("x") != nil || none.Keys() != nil {
		t.Error("nil object")
	}
	none.Delete("x")
}

func TestClone(t *testing.T) {
	inner := NewObject("k", 1.0)
	o := NewObject("in", inner, "list", []any{1.0})
	shallow := o.Clone()
	deep := Clone(o).(*Object)
	inner.Set("k", 2.0)
	o.Set("new", true)
	if shallow.Has("new") || deep.Has("new") {
		t.Error("a copy took a key set on the original")
	}
	if got := string(MustMarshal(shallow)); got != `{"in":{"k":2},"list":[1]}` {
		t.Errorf("shallow: %s", got)
	}
	if got := string(MustMarshal(deep)); got != `{"in":{"k":1},"list":[1]}` {
		t.Errorf("deep: %s", got)
	}
}

func TestMarshalTypes(t *testing.T) {
	v := []any{int(1), int32(2), int64(3), float32(0.5), json.Number("1e2"), []string{"a", "b"}, Raw(`{"r":1}`), math.NaN(), math.Inf(-1), (*Object)(nil)}
	if got := string(MustMarshal(v)); got != `[1,2,3,0.5,100,["a","b"],{"r":1},null,null,null]` {
		t.Errorf("got %s", got)
	}
	if _, err := Marshal(struct{}{}); err == nil {
		t.Error("Marshal of a struct succeeded")
	}
	b, _ := MarshalIndent([]any{1.0}, "123456789012")
	if string(b) != "[\n12345678901\n]" {
		t.Errorf("indent past 10: %q", b)
	}
	if b, _ := json.Marshal(map[string]any{"o": NewObject("z", 1, "a", "<&>")}); string(b) != `{"o":{"z":1,"a":"\u003c\u0026\u003e"}}` {
		// encoding/json re-escapes HTML in what MarshalJSON returns; the object's order stays.
		t.Errorf("inside encoding/json: %s", b)
	}
}

func TestStringsKeepLoneSurrogates(t *testing.T) {
	v, err := Parse([]byte(`"a\ud800b"`))
	if err != nil {
		t.Fatal(err)
	}
	s := v.(string)
	if Len16(s) != 3 {
		t.Errorf("Len16 = %d", Len16(s))
	}
	if got := Quote(s); got != `"a\ud800b"` {
		t.Errorf("Quote = %s", got)
	}
	hi, _ := Parse([]byte(`"\ud83d"`))
	lo, _ := Parse([]byte(`"\ude00"`))
	if got, want := Quote(hi.(string)+lo.(string)), "\"\U0001F600\""; got != want {
		t.Errorf("joined halves = %q, want %q", got, want)
	}
	if got := Quote(lo.(string) + hi.(string)); got != `"\ude00\ud83d"` {
		t.Errorf("low then high = %s", got)
	}
	var none *Object
	if none.Clone() != nil {
		t.Error("nil Clone")
	}
	if got := Quote("bad\xffbyte"); got != "\"bad\uFFFDbyte\"" {
		t.Errorf("Quote(invalid) = %q", got)
	}
}

func TestParseBody(t *testing.T) {
	v, err := ParseBody([]byte("\xef\xbb\xbf {\"b\":1,\"a\":2} "))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(MustMarshal(v)); got != `{"b":1,"a":2}` {
		t.Errorf("got %s", got)
	}
	if _, err := Parse([]byte("\xef\xbb\xbf{}")); err == nil {
		t.Error("Parse took a byte order mark, which JSON.parse refuses")
	}
	for _, bad := range []string{`{"__proto__":{}}`, `[{"a":{"constructor":{"prototype":{}}}}]`} {
		if _, err := ParseBody([]byte(bad)); !errors.Is(err, ErrForbidden) {
			t.Errorf("ParseBody(%s) = %v, want ErrForbidden", bad, err)
		}
		if _, err := Parse([]byte(bad)); err != nil {
			t.Errorf("Parse(%s) = %v, JSON.parse takes it", bad, err)
		}
	}
	for _, bad := range []string{``, `  `, `{`, `{} x`, `{}}`, `[1,]`, `{"a":1,}`, `01`, `NaN`, `'a'`} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("Parse(%q) succeeded", bad)
		}
	}
}

func TestJSHelpers(t *testing.T) {
	for v, want := range map[any]bool{nil: false, false: false, true: true, 0.0: false, 2.0: true, "": false, "0": true, json.Number("0"): false} {
		if Truthy(v) != want {
			t.Errorf("Truthy(%v) != %v", v, want)
		}
	}
	if Truthy(math.NaN()) || !Truthy([]any{}) || !Truthy(NewObject()) {
		t.Error("Truthy of NaN, [] or {}")
	}
	cases := []struct {
		v    any
		want string
	}{
		{nil, "null"}, {true, "true"}, {1e21, "1e+21"}, {math.Inf(-1), "-Infinity"}, {math.NaN(), "NaN"},
		{json.Number("2.50"), "2.5"}, {"s", "s"}, {[]any{1.0, nil, "x", []any{2.0, 3.0}}, "1,,x,2,3"}, {NewObject(), "[object Object]"},
	}
	for _, c := range cases {
		if got := String(c.v); got != c.want {
			t.Errorf("String(%v) = %q, want %q", c.v, got, c.want)
		}
	}
	if got := Trim("\u00a0 a b\u3000\ufeff\u2028"); got != "a b" {
		t.Errorf("Trim = %q", got)
	}
	if Trim("\u0085a") != "\u0085a" || IsSpace(0x85) {
		t.Error("U+0085 is not JS white space")
	}
	// Expected values are Node 22's toLowerCase().
	for in, want := range map[string]string{
		"ABC":       "abc",
		"\u0130nfo": "i\u0307nfo",
		"\u212A":    "k",
		"ΟΔΟΣ":      "οδος",
		"ΑΣ@x":      "ας@x",
		"ΑΣ.com":    "ασ.com",
		"ΑΣ'":       "ας'",
		"ΑΣ\u0301Β": "ασ\u0301β",
		"Σ":         "σ",
		" Σ ":       " σ ",
		"1Σ":        "1σ",
		"ǅΣ":        "ǆς",
		"ΑΣΣ":       "ασς",
	} {
		if got := ToLower(in); got != want {
			t.Errorf("ToLower(%q) = %q, want %q", in, got, want)
		}
	}
	if Len16("a\U0001F600\u00e9") != 4 {
		t.Error("Len16")
	}
}
