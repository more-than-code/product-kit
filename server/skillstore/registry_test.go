package skillstore_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/more-than-code/product-kit/server/skillstore"
)

const commit = "ac1b824c0cb7b8e362a41ddf75b6930e524429e9"

func sri(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
}

// lockFor builds a registry-lock.json holding one skill, with its files in
// the given order. Skill Forge's lock orders them as its installer does (not
// byte order: LICENSE, references/…, then SKILL.md), and the integrity is
// over that order, so the order here is not sorted on purpose.
func lockFor(name, version string, order []string, files map[string]string) []byte {
	var entries, tree []string
	for _, f := range order {
		h := sri(files[f])
		entries = append(entries, `"`+f+`":"`+h+`"`)
		tree = append(tree, f+"\x00"+h)
	}
	pkg := `{"name":"` + name + `","version":"` + version + `","type":"skill","integrity":"` +
		sri(strings.Join(tree, "\n")) + `","files":{` + strings.Join(entries, ",") + `}}`
	return []byte(`{"name":"skill-forge","packages":{"":{"name":"skill-forge"},` +
		`"inventory/skills/other":{"name":"other","version":"1.0.0","type":"skill","integrity":"x","files":{"SKILL.md":"x"}},` +
		`"inventory/skills/` + name + `":` + pkg + `}}`)
}

var regFiles = map[string]string{
	"LICENSE":                "Apache-2.0\n",
	"references/rubric.json": `{"score":[1,2,3]}`,
	"SKILL.md":               "---\nname: report-score\n---\nScore the report.\n",
}

var regOrder = []string{"LICENSE", "references/rubric.json", "SKILL.md"}

func TestFromRegistry(t *testing.T) {
	lock := lockFor("report-score", "0.3.1", regOrder, regFiles)
	if !json.Valid(lock) {
		t.Fatal("bad fixture")
	}
	v, err := skillstore.FromRegistry(lock, "report-score", commit, regFiles)
	if err != nil {
		t.Fatal(err)
	}
	if v.Skill != "report-score" || v.Version != "0.3.1" || v.Source != "skill-forge@"+commit ||
		v.Content != regFiles["SKILL.md"] || len(v.Files) != 2 || v.Files["references/rubric.json"] != regFiles["references/rubric.json"] {
		t.Fatalf("FromRegistry = %+v", v)
	}
	if !v.Verify() {
		t.Fatal("version does not verify")
	}
}

func TestFromRegistryRefuses(t *testing.T) {
	lock := lockFor("report-score", "0.3.1", regOrder, regFiles)
	with := func(change func(m map[string]string)) map[string]string {
		m := map[string]string{}
		for k, v := range regFiles {
			m[k] = v
		}
		change(m)
		return m
	}
	cases := map[string]struct {
		lock   []byte
		name   string
		commit string
		files  map[string]string
	}{
		"changed file":  {lock, "report-score", commit, with(func(m map[string]string) { m["SKILL.md"] += "x" })},
		"missing file":  {lock, "report-score", commit, with(func(m map[string]string) { delete(m, "LICENSE") })},
		"extra file":    {lock, "report-score", commit, with(func(m map[string]string) { m["extra.md"] = "x" })},
		"renamed file":  {lock, "report-score", commit, with(func(m map[string]string) { m["LICENCE"] = m["LICENSE"]; delete(m, "LICENSE") })},
		"unknown skill": {lock, "nope", commit, regFiles},
		"short commit":  {lock, "report-score", "ac1b824", regFiles},
		"bad lock":      {[]byte("{"), "report-score", commit, regFiles},
		"bad integrity": {[]byte(strings.Replace(string(lock), `"integrity":"sha256-`, `"integrity":"sha256-A`, 1)), "report-score", commit, regFiles},
		// The lock's own order makes its integrity: the same entries listed in another order fail.
		"reordered lock": {reordered(t, lock), "report-score", commit, regFiles},
	}
	for name, c := range cases {
		if _, err := skillstore.FromRegistry(c.lock, c.name, c.commit, c.files); !errors.Is(err, skillstore.ErrRegistry) {
			t.Errorf("%s: err = %v, want ErrRegistry", name, err)
		}
	}
}

// reordered is lock with SKILL.md moved before references/rubric.json, the
// integrity left as computed for the original order.
func reordered(t *testing.T, lock []byte) []byte {
	t.Helper()
	entry := func(f string) string { return `"` + f + `":"` + sri(regFiles[f]) + `"` }
	from := entry("references/rubric.json") + "," + entry("SKILL.md")
	to := entry("SKILL.md") + "," + entry("references/rubric.json")
	out := strings.Replace(string(lock), from, to, 1)
	if out == string(lock) {
		t.Fatal("reorder fixture did not apply")
	}
	return []byte(out)
}

func TestFromRegistryNeedsSkillMD(t *testing.T) {
	files := map[string]string{"README.md": "x"}
	lock := lockFor("report-score", "0.3.1", []string{"README.md"}, files)
	if _, err := skillstore.FromRegistry(lock, "report-score", commit, files); !errors.Is(err, skillstore.ErrRegistry) {
		t.Fatalf("err = %v, want ErrRegistry", err)
	}
}
