package approval

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
)

// Choices is what the person chose for one connected app: for each area of the product, and for new
// records under the key "creates", whether a change waits (true) or saves without asking (false).
// A key it does not hold waits. The product names the areas (Gate.Area) and stores the value with the
// connection. Deletes and the tools in Gate.Always have no key: they always wait.
//
// Only the signed-in person sets it. No tool may read or change it.
type Choices map[string]bool

// ErrNotOffered is a choice about an area the person was not shown.
var ErrNotOffered = errors.New("approval: choice not offered")

// DefaultChoices are a connection's choices before the person changes them: every area waits, new
// records save at once.
func DefaultChoices() Choices { return Choices{string(Creates): false} }

// ParseChoices is what the connect screen posts, read back. offered are the keys it listed: the areas
// this app may reach, and "creates" when it had that row. withoutAsking are the keys the person set to
// save without asking. An offered key that is not among them waits, so
// a field that got lost asks too often, never too rarely. A key that was not offered is
// ErrNotOffered, and then nothing is to be stored.
func ParseChoices(offered, withoutAsking []string) (Choices, error) {
	c := DefaultChoices()
	for _, key := range offered {
		c[key] = true
	}
	for _, key := range withoutAsking {
		if !slices.Contains(offered, key) {
			return nil, ErrNotOffered
		}
		c[key] = false
	}
	return c, nil
}

// Set returns a copy of c with one key changed, for the app's list in Settings. offered is as in
// ParseChoices.
func (c Choices) Set(offered []string, key string, waits bool) (Choices, error) {
	if !slices.Contains(offered, key) {
		return nil, ErrNotOffered
	}
	out := Choices{}
	maps.Copy(out, c)
	out[key] = waits
	return out, nil
}

// Waits reports whether a change to an area, or a new record ("creates"), waits.
func (c Choices) Waits(key string) bool {
	waits, ok := c[key]
	return waits || !ok
}

// DecideFor is Decide for a connection with its own choices. A tool in Always and every delete wait,
// a new record follows its own choice, and an edit follows its tool's area; an edit whose tool has no
// area waits. A tool listed as Deletes waits whatever KindOf makes of the call, since KindOf reads the
// assistant's arguments.
func (g Gate) DecideFor(c Choices, tool string, readOnly bool, args json.RawMessage) (Kind, bool) {
	kind, held := g.Decide(nil, tool, readOnly, args) // nil Settings: every kind waits
	listed, gated := g.Gated[tool]
	if !gated || !held || listed == Deletes || g.always(tool) {
		return kind, held
	}
	switch kind {
	case Creates:
		return kind, c.Waits(string(Creates))
	case Edits:
		area, ok := g.Area[tool]
		return kind, !ok || Kind(area).known() || c.Waits(area)
	}
	return kind, true
}
