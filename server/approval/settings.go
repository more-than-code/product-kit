package approval

import (
	"maps"
	"slices"
)

// Kind is the kind of write a change is.
type Kind string

const (
	Edits   Kind = "edits"
	Deletes Kind = "deletes"
	Creates Kind = "creates"
)

// Kinds are the kinds in display order.
var Kinds = []Kind{Edits, Deletes, Creates}

func (k Kind) known() bool { return slices.Contains(Kinds, k) }

// Settings says which kinds wait for the person. A kind it does not hold waits.
type Settings map[Kind]bool

// Defaults are the settings before the person changes them: edits and deletes wait, new records save
// at once (Joe, 2026-12-21).
func Defaults() Settings {
	return Settings{Edits: true, Deletes: true, Creates: false}
}

// Merge is the stored value read back: Defaults, then each known kind in stored. Unknown keys are
// dropped.
func Merge(stored map[string]bool) Settings { return Defaults().With(stored) }

// With returns a copy of s with each known kind in set changed. Unknown keys are dropped.
func (s Settings) With(set map[string]bool) Settings {
	out := Settings{}
	maps.Copy(out, s)
	for _, k := range Kinds {
		if v, ok := set[string(k)]; ok {
			out[k] = v
		}
	}
	return out
}

// Waits reports whether k waits. An unknown kind waits, whatever s says.
func (s Settings) Waits(k Kind) bool {
	waits, ok := s[k]
	return waits || !ok || !k.known()
}
