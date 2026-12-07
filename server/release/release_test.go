package release_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/more-than-code/product-kit/server/release"
)

const changelog = "# Changelog\n\nWhat changed in each release.\n\n" +
	"## Unreleased\n- New tool `request_upload`.\n\n" +
	"## v0.2.56 — 2026-12-06\n- The console works on a phone.\n- Run `install.sh enroll --approve`.\n- No migration.\n- Four.\n\n" +
	"## release-2026-12-06c — 2026-12-06\n- Resolve takes the merged PR.\n\n" +
	"## v0.2.55 — 2026-12-05\n- Enrol a host.\n"

func TestParse(t *testing.T) {
	rs, err := release.Parse(strings.ReplaceAll(changelog, "\n", "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []release.Release{
		{Version: "unreleased", Changes: []string{"New tool `request_upload`."}},
		{Version: "0.2.56", Date: "2026-12-06", Changes: []string{"The console works on a phone.", "Run `install.sh enroll --approve`.", "No migration.", "Four."}},
		{Version: "release-2026-12-06c", Date: "2026-12-06", Changes: []string{"Resolve takes the merged PR."}},
		{Version: "0.2.55", Date: "2026-12-05", Changes: []string{"Enrol a host."}},
	}
	if !reflect.DeepEqual(rs, want) {
		t.Fatalf("Parse =\n%+v\nwant\n%+v", rs, want)
	}
	titles := []string{}
	for _, r := range rs {
		titles = append(titles, r.Title()+"#"+release.Anchor(r.Version))
	}
	if got := strings.Join(titles, " "); got != "Unreleased#unreleased v0.2.56#v0.2.56 release-2026-12-06c#release-2026-12-06c v0.2.55#v0.2.55" {
		t.Errorf("titles and anchors: %s", got)
	}
}

func TestParseRefuses(t *testing.T) {
	cases := map[string]string{
		"empty":                "# Changelog\n\nnothing yet\n",
		"no changes":           "## v1.0.0 — 2026-01-01\n",
		"last has no changes":  "## v1.0.1 — 2026-01-02\n- a\n## v1.0.0 — 2026-01-01\n",
		"hyphen separator":     "## v1.0.0 - 2026-01-01\n- a\n",
		"bare semver":          "## 1.0.0 — 2026-01-01\n- a\n",
		"leading zero":         "## v1.01.0 — 2026-01-01\n- a\n",
		"upper-case name":      "## Release-1 — 2026-01-01\n- a\n",
		"v-name":               "## v2 — 2026-01-01\n- a\n",
		"name unreleased":      "## unreleased — 2026-01-01\n- a\n",
		"bad date":             "## v1.0.0 — 2026-02-30\n- a\n",
		"no date":              "## v1.0.0\n- a\n",
		"unreleased not first": "## v1.0.0 — 2026-01-01\n- a\n## Unreleased\n- b\n",
		"version goes up":      "## v1.0.0 — 2026-01-02\n- a\n## v1.0.1 — 2026-01-01\n- b\n",
		"same version":         "## v1.0.0 — 2026-01-02\n- a\n## v1.0.0 — 2026-01-01\n- b\n",
		"date goes up":         "## r-1 — 2026-01-01\n- a\n## r-0 — 2026-01-02\n- b\n",
		"same name":            "## r-1 — 2026-01-02\n- a\n## r-1 — 2026-01-01\n- b\n",
		"bullet before":        "- a\n## v1.0.0 — 2026-01-01\n- b\n",
		"star bullet":          "## v1.0.0 — 2026-01-01\n* a\n",
		"empty bullet":         "## v1.0.0 — 2026-01-01\n- \n",
		"prose after heading":  "## v1.0.0 — 2026-01-01\n- a\nmore text\n",
		"sub-heading":          "## v1.0.0 — 2026-01-01\n- a\n### Fixed\n- b\n",
	}
	for name, text := range cases {
		if rs, err := release.Parse(text); err == nil {
			t.Errorf("%s: Parse = %+v, want an error", name, rs)
		}
	}
	_, err := release.Parse("# T\n\n## v1.0.0 — 2026-01-01\n- a\nprose\n")
	if err == nil || !strings.Contains(err.Error(), "line 5") {
		t.Errorf("error does not name the line: %v", err)
	}
}

func TestParseSet(t *testing.T) {
	en := "## v0.4.3 — 2026-12-07\n- Common issues is now called Trouble spots.\n- Small polish.\n## v0.4.2 — 2026-12-06\n- New in Practice.\n"
	ja := "## v0.4.3 — 2026-12-07\n- 「よくあるミス」の名前が「苦手ポイント」になりました。\n## v0.4.2 — 2026-12-06\n- 練習に新機能。\n"
	set, err := release.ParseSet(map[string]string{"en": en, "ja": ja}, "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(set["en"][0].Changes) != 2 || set["ja"][0].Changes[0] != "「よくあるミス」の名前が「苦手ポイント」になりました。" {
		t.Errorf("set = %+v", set)
	}
	for name, ja := range map[string]string{
		"missing release": "## v0.4.3 — 2026-12-07\n- a\n",
		"other date":      "## v0.4.3 — 2026-12-08\n- a\n## v0.4.2 — 2026-12-06\n- b\n",
		"other version":   "## v0.4.4 — 2026-12-07\n- a\n## v0.4.2 — 2026-12-06\n- b\n",
		"does not parse":  "## v0.4.3\n",
	} {
		if _, err := release.ParseSet(map[string]string{"en": en, "ja": ja}, "en"); err == nil || !strings.HasPrefix(err.Error(), "ja: ") {
			t.Errorf("%s: err = %v, want one naming ja", name, err)
		}
	}
	if _, err := release.ParseSet(map[string]string{"ja": ja}, "en"); err == nil {
		t.Error("a set without its base language passed")
	}
}

func TestLatestReleasedHighlights(t *testing.T) {
	rs, _ := release.Parse(changelog)
	latest, ok := release.Latest(rs)
	if !ok || latest.Version != "0.2.56" {
		t.Fatalf("Latest = %+v, %v", latest, ok)
	}
	latest.Changes[0] = "changed"
	if rs[1].Changes[0] == "changed" {
		t.Error("Latest shares its changes with the list")
	}
	if got := release.Highlights(rs[1], 3); got != "The console works on a phone; Run `install.sh enroll --approve`; No migration" {
		t.Errorf("Highlights = %q", got)
	}
	if got := release.Highlights(rs[3], 3); got != "Enrol a host" {
		t.Errorf("Highlights of one = %q", got)
	}
	if got := release.Released(rs, 2); len(got) != 2 || got[0].Version != "0.2.56" || got[1].Version != "release-2026-12-06c" {
		t.Errorf("Released(2) = %+v", got)
	}
	if got := release.Released(rs, -1); len(got) != 3 {
		t.Errorf("Released(-1) has %d", len(got))
	}
	only, _ := release.Parse("## Unreleased\n- a\n")
	if _, ok := release.Latest(only); ok {
		t.Error("Latest found a release in an unreleased-only file")
	}
}

func TestIsUnseen(t *testing.T) {
	rs, _ := release.Parse(changelog)
	for seen, want := range map[string]bool{
		"":                    true,
		"0.2.56":              false,
		"0.2.55":              true,
		"release-2026-12-06c": true,
		"0.2.9":               true,  // no longer listed
		"0.3.0":               false, // a client ahead of this server
		"unreleased":          true,
	} {
		if got := release.IsUnseen(seen, rs); got != want {
			t.Errorf("IsUnseen(%q) = %v, want %v", seen, got, want)
		}
	}
	only, _ := release.Parse("## Unreleased\n- a\n")
	if release.IsUnseen("", only) {
		t.Error("unseen with nothing released")
	}
}
