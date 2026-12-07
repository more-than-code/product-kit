// Package release reads a product's release notes, kept as one Markdown
// changelog (and one per extra language), for its "What's new" page, the
// MCP whats_new tool and the line in the MCP server instructions.
//
// The format, the same in every product:
//
//	# Changelog                       (optional title and prose)
//
//	## Unreleased                     (optional, first only, no date)
//	- A change merged since the last release.
//
//	## v0.2.56 — 2026-12-06           (a version, an em dash, the date)
//	- One change, on one line. `inline code` is the only markup.
//
//	## release-2026-12-06c — 2026-12-06   (or a release name)
//	- ...
//
// A release is named by a semantic version (vX.Y.Z, stored without the v)
// or by a release name in lower case (a-z, 0-9, ".", "-"). Releases run
// newest first: dates never go up, versions go strictly down, names are
// unique, and each release has at least one change. The bullets are kept as
// written, backticks included: agents read them as text, and a page splits
// the code spans (web/release-notes).
//
// Each product keeps its own notes, its own answer shapes and where a
// person's "seen" release is stored.
package release

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Unreleased is the Version of the entry that collects changes merged
// since the last release ("## Unreleased"). It may only come first.
const Unreleased = "unreleased"

// Release is one release: its version or name, its date (YYYY-MM-DD, empty
// for Unreleased) and its changes, newest file order kept.
type Release struct {
	Version string   `json:"version"`
	Date    string   `json:"date,omitempty"`
	Changes []string `json:"changes"`
}

// Semver reports whether the release is named by a semantic version.
func (r Release) Semver() bool {
	_, ok := semver(r.Version)
	return ok
}

// Title is the release's name as shown: "v0.2.56", "release-2026-12-06c"
// or "Unreleased".
func (r Release) Title() string {
	switch {
	case r.Version == Unreleased:
		return "Unreleased"
	case r.Semver():
		return "v" + r.Version
	default:
		return r.Version
	}
}

// Anchor is the release's id on the What's new page, so a link such as a
// bell row's can open it: "v0.2.56", "release-2026-12-06c", "unreleased".
func Anchor(version string) string {
	if _, ok := semver(version); ok {
		return "v" + version
	}
	return version
}

var (
	part        = `(0|[1-9]\d{0,8})`
	semverRe    = regexp.MustCompile(`^` + part + `\.` + part + `\.` + part + `$`)
	nameRe      = regexp.MustCompile(`^[a-z][a-z0-9.-]{0,63}$`)
	headingRe   = regexp.MustCompile(`^## (\S+) — (\d{4}-\d{2}-\d{2})$`)
	unreleasedH = "## Unreleased"
	bulletRe    = regexp.MustCompile(`^- (\S.*)$`)
)

func semver(v string) ([3]int, bool) {
	m := semverRe.FindStringSubmatch(v)
	if m == nil {
		return [3]int{}, false
	}
	var out [3]int
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out, true
}

func compare(a, b [3]int) int {
	for i := range a {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// label turns a heading's label into a Version: vX.Y.Z loses its v, a name
// stays. A bare X.Y.Z, a v-name or anything else is refused.
func label(s string) (string, bool) {
	if strings.HasPrefix(s, "v") {
		if _, ok := semver(s[1:]); ok {
			return s[1:], true
		}
		return "", false
	}
	if _, ok := semver(s); ok || !nameRe.MatchString(s) || s == Unreleased {
		return "", false
	}
	return s, true
}

// Parse reads one changelog. The error names the line that does not fit.
func Parse(text string) ([]Release, error) {
	var out []Release
	seen := map[string]bool{}
	var lastSemver *[3]int
	lastDate := ""
	for i, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		n := i + 1
		line = strings.TrimRight(line, " \t")
		switch {
		case line == "":
		case line == unreleasedH:
			if len(out) > 0 {
				return nil, fmt.Errorf("line %d: Unreleased may only be the first release", n)
			}
			out = append(out, Release{Version: Unreleased})
		case strings.HasPrefix(line, "## "):
			m := headingRe.FindStringSubmatch(line)
			if m == nil {
				return nil, fmt.Errorf("line %d: a release heading is \"## vX.Y.Z — YYYY-MM-DD\", \"## name — YYYY-MM-DD\" or \"## Unreleased\"", n)
			}
			v, ok := label(m[1])
			if !ok {
				return nil, fmt.Errorf("line %d: %q is neither vX.Y.Z nor a lower-case release name", n, m[1])
			}
			if _, err := time.Parse("2006-01-02", m[2]); err != nil {
				return nil, fmt.Errorf("line %d: bad date", n)
			}
			if err := endRelease(out); err != nil {
				return nil, fmt.Errorf("line %d: %w", n, err)
			}
			if seen[v] {
				return nil, fmt.Errorf("line %d: %s appears twice", n, m[1])
			}
			if lastDate != "" && m[2] > lastDate {
				return nil, fmt.Errorf("line %d: releases must be newest first (date)", n)
			}
			if sv, ok := semver(v); ok {
				if lastSemver != nil && compare(sv, *lastSemver) >= 0 {
					return nil, fmt.Errorf("line %d: releases must be newest first (version)", n)
				}
				lastSemver = &sv
			}
			seen[v], lastDate = true, m[2]
			out = append(out, Release{Version: v, Date: m[2]})
		case strings.HasPrefix(line, "-"):
			m := bulletRe.FindStringSubmatch(line)
			if m == nil || len(out) == 0 {
				return nil, fmt.Errorf("line %d: a change is \"- text\" under a release heading", n)
			}
			out[len(out)-1].Changes = append(out[len(out)-1].Changes, m[1])
		case len(out) == 0 && (strings.HasPrefix(line, "# ") || !strings.HasPrefix(line, "#")):
			// The title and prose before the first release.
		default:
			return nil, fmt.Errorf("line %d: only \"- \" changes may follow a release heading", n)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no releases")
	}
	if err := endRelease(out); err != nil {
		return nil, err
	}
	return out, nil
}

func endRelease(out []Release) error {
	if len(out) > 0 && len(out[len(out)-1].Changes) == 0 {
		return fmt.Errorf("%s has no changes", out[len(out)-1].Title())
	}
	return nil
}

// ParseSet reads the same notes in several languages: texts maps a
// language (such as "en", "ja") to its changelog, and base names the one
// the others must match. Every language must list the same releases with
// the same dates, in the same order; the number of changes may differ.
func ParseSet(texts map[string]string, base string) (map[string][]Release, error) {
	if _, ok := texts[base]; !ok {
		return nil, fmt.Errorf("no %s changelog", base)
	}
	out := make(map[string][]Release, len(texts))
	for lang, text := range texts {
		rs, err := Parse(text)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", lang, err)
		}
		out[lang] = rs
	}
	want := out[base]
	for lang, rs := range out {
		if len(rs) != len(want) {
			return nil, fmt.Errorf("%s: %d releases, %s has %d", lang, len(rs), base, len(want))
		}
		for i := range rs {
			if rs[i].Version != want[i].Version || rs[i].Date != want[i].Date {
				return nil, fmt.Errorf("%s: release %d is %s %s, %s has %s %s", lang, i+1, rs[i].Title(), rs[i].Date, base, want[i].Title(), want[i].Date)
			}
		}
	}
	return out, nil
}

// Latest is the newest release, skipping Unreleased. ok is false when
// nothing has been released.
func Latest(rs []Release) (Release, bool) {
	for _, r := range rs {
		if r.Version != Unreleased {
			return copyRelease(r), true
		}
	}
	return Release{}, false
}

// Released returns up to n releases, newest first, without Unreleased; n
// below zero means all.
func Released(rs []Release, n int) []Release {
	out := []Release{}
	for _, r := range rs {
		if r.Version == Unreleased {
			continue
		}
		if n >= 0 && len(out) == n {
			break
		}
		out = append(out, copyRelease(r))
	}
	return out
}

func copyRelease(r Release) Release {
	r.Changes = append([]string(nil), r.Changes...)
	return r
}

// Highlights joins the release's first n changes with "; ", each without
// its closing full stop, for a one-line summary such as the MCP server
// instructions' "New in this release: ...".
func Highlights(r Release, n int) string {
	items := r.Changes
	if n >= 0 && len(items) > n {
		items = items[:n]
	}
	parts := make([]string, len(items))
	for i, c := range items {
		parts[i] = strings.TrimRight(c, ".")
	}
	return strings.Join(parts, "; ")
}

// IsUnseen reports whether a person who last opened the notes at version
// seen (empty for never) has a newer release to read. A seen version that
// is not in the notes counts as unseen, unless both are semantic versions
// and seen is the newer (a client ahead of this server).
func IsUnseen(seen string, rs []Release) bool {
	latest, ok := Latest(rs)
	if !ok || seen == latest.Version {
		return false
	}
	if a, ok := semver(seen); ok {
		if b, ok := semver(latest.Version); ok && compare(a, b) > 0 {
			return false
		}
	}
	return true
}
