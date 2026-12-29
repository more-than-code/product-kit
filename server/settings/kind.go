package settings

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/usage/price"
)

// Kind is what a setting's value is. A value is a text everywhere: in the table, the environment and the
// answers.
type Kind string

const (
	USD      Kind = "usd"      // US dollars: "5", "2.5"
	Count    Kind = "count"    // a whole number: "40"
	Duration Kind = "duration" // a whole number and its unit, s, m, h or d: "10m", "30d"
	Choice   Kind = "choice"   // one of Choices
	Switch   Kind = "switch"   // "on" or "off"
	Text     Kind = "text"     // one line, such as a model's name
	// Secret is only ever "set" or "not set", and changed on the server.
	Secret Kind = "secret"
)

// None is the text of an Optional number without a limit. It is never 0.
const None = "none"

const (
	// maxCount is the largest number that JavaScript reads exactly.
	maxCount = 1 << 53
	// maxSeconds keeps a Duration inside time.Duration: 100 years.
	maxSeconds = 100 * 365 * 24 * 60 * 60
	// maxText is a guard on what is stored, not a product's choice: Valid is.
	maxText = 1000
)

var (
	keyForm = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,99}$`)
	units   = []struct {
		unit    byte
		seconds int64
	}{{'d', 86400}, {'h', 3600}, {'m', 60}, {'s', 1}}
)

func (k Kind) number() bool { return k == USD || k == Count || k == Duration }

// check finds mistakes in the list.
func (d *Setting) check() error {
	fail := func(what string) error { return fmt.Errorf("settings: %q %s", d.Key, what) }
	most := d.Kind.most()
	switch {
	case !keyForm.MatchString(d.Key):
		return fail("is not a key: lower case letters, digits and _ . -")
	case d.Section == "":
		return fail("needs a Section")
	case !slices.Contains([]Kind{USD, Count, Duration, Choice, Switch, Text, Secret}, d.Kind):
		return fail("has an unknown Kind")
	case !slices.Contains([]Order{SavedWins, ServerWins, ServerOnly}, d.Order):
		return fail("has an unknown Order")
	case !slices.Contains([]Effect{Now, Restart, Elsewhere}, d.Effect):
		return fail("has an unknown Effect")
	case d.Order != SavedWins && d.Env == "":
		return fail("needs an Env for its Order")
	case d.Kind == Secret && (d.Order != ServerOnly || d.Default != ""):
		return fail("is a Secret: it needs ServerOnly and no Default")
	case !d.Kind.number() && (d.Optional || d.Zero || d.Min != 0 || d.Max != 0):
		return fail("is no number: no Optional, Zero, Min or Max")
	case d.Min < 0 || d.Max < 0 || d.Min > most || d.Max > most || d.Max != 0 && d.Max < d.Min:
		return fail("needs 0 <= Min <= Max, within its Kind")
	case (d.Kind == Choice) != (len(d.Choices) > 0) || slices.Contains(d.Choices, ""):
		return fail("needs Choices exactly when it is a Choice")
	case d.Valid != nil && d.Kind != Text:
		return fail("can have Valid only as a Text")
	}
	if d.Default == "" {
		if d.Kind == Choice || d.Kind.number() && !d.Optional && d.Order != ServerOnly {
			return fail("needs a Default")
		}
		return nil
	}
	if _, code := d.parse(d.Default); code != "" {
		return fail("has a Default that is " + code)
	}
	return nil
}

// fallback is the Default in its one form.
func (d *Setting) fallback() string {
	switch {
	case d.Default != "":
		v, _ := d.parse(d.Default)
		return v
	case d.Kind == Switch:
		return "off"
	case d.Optional:
		return None
	}
	return ""
}

func (k Kind) most() int64 {
	switch k {
	case USD:
		return price.MaxUSD * 1_000_000
	case Duration:
		return maxSeconds
	}
	return maxCount
}

// parse reads a value and gives it its one form, or a field's code.
func (d *Setting) parse(text string) (string, string) {
	text = strings.TrimSpace(text)
	switch d.Kind {
	case Choice:
		if !slices.Contains(d.Choices, text) {
			return "", FieldInvalid
		}
		return text, ""
	case Switch:
		if text != "on" && text != "off" {
			return "", FieldInvalid
		}
		return text, ""
	case Text:
		if text == "" || len(text) > maxText || strings.ContainsFunc(text, func(r rune) bool { return r < ' ' || r == 0x7f || r == '\uFFFD' }) ||
			d.Valid != nil && d.Valid(text) != nil {
			return "", FieldInvalid
		}
		return text, ""
	case USD, Count, Duration:
		if text == None {
			if !d.Optional {
				return "", FieldNoLimit
			}
			return None, ""
		}
		n, err := d.Kind.read(text)
		most := d.Max
		if most == 0 {
			most = d.Kind.most()
		}
		switch {
		case err != nil:
			return "", FieldInvalid
		case n > most:
			return "", FieldTooLarge
		case n == 0 && !d.Zero, n > 0 && n < d.Min:
			return "", FieldTooSmall
		}
		return d.Kind.write(n), ""
	}
	return "", FieldInvalid
}

var errNumber = errors.New("settings: not a number of its kind")

// read is a number's text as micro-USD, a count or seconds.
func (k Kind) read(text string) (int64, error) {
	if k == USD {
		return price.ParseUSD(text)
	}
	unit := int64(1)
	if k == Duration {
		if text == "0" {
			return 0, nil
		}
		at := slices.IndexFunc(units, func(u struct {
			unit    byte
			seconds int64
		}) bool {
			return text != "" && text[len(text)-1] == u.unit
		})
		if at < 0 {
			return 0, errNumber
		}
		text, unit = text[:len(text)-1], units[at].seconds
	}
	if text == "" || len(text) > 16 || strings.Trim(text, "0123456789") != "" {
		return 0, errNumber
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, errNumber
	}
	if n > k.most()/unit {
		return k.most() + 1, nil // too large, and no overflow
	}
	return n * unit, nil
}

// write is the one form of a number's text.
func (k Kind) write(n int64) string {
	switch k {
	case USD:
		text := fmt.Sprintf("%d.%06d", n/1_000_000, n%1_000_000)
		return strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
	case Duration:
		for _, u := range units {
			if n > 0 && n%u.seconds == 0 {
				return strconv.FormatInt(n/u.seconds, 10) + string(u.unit)
			}
		}
	}
	return strconv.FormatInt(n, 10)
}

// bounds are Min and Max as texts, "" for none.
func (d *Setting) bounds() (least, most string) {
	if d.Min > 0 {
		least = d.Kind.write(d.Min)
	}
	if d.Max > 0 {
		most = d.Kind.write(d.Max)
	}
	return least, most
}

// takes says what a variable may hold, for the error at start.
func (d *Setting) takes() string {
	var what string
	switch d.Kind {
	case USD:
		what = `an amount in US dollars such as "5" or "2.50"`
	case Count:
		what = "a whole number"
	case Duration:
		what = `a whole number with s, m, h or d, such as "10m"`
	case Choice:
		what = "one of " + strings.Join(d.Choices, ", ")
	case Switch:
		what = "on or off"
	default:
		return "one line that the product can use"
	}
	least, most := d.bounds()
	switch {
	case least != "" && d.Zero:
		what += ", at least " + least + " or 0"
	case least != "":
		what += ", at least " + least
	case d.Kind.number() && !d.Zero:
		what += ", more than 0"
	}
	if most != "" {
		what += ", at most " + most
	}
	if d.Optional {
		what += `, or "` + None + `" for no limit`
	}
	return what
}

// Values reads settings by key. Asking for a key that is not in the list, or as another kind than it is, is
// a mistake in the program and panics.
type Values struct {
	byKey  map[string]*Setting
	values map[string]string
}

func (v Values) get(key string, kind Kind) string {
	if d := v.byKey[key]; d == nil || d.Kind != kind {
		panic(fmt.Sprintf("settings: %q is not in the list as %s", key, kind))
	}
	return v.values[key]
}

func (v Values) number(key string, kind Kind) (int64, bool) {
	text := v.get(key, kind)
	if text == None || text == "" {
		return 0, false
	}
	n, err := kind.read(text)
	return n, err == nil
}

// USD is an amount in micro-USD; ok is false for no limit, or for a ServerOnly setting that is not set.
func (v Values) USD(key string) (microUSD int64, ok bool) { return v.number(key, USD) }

// Count is a whole number; ok as for USD.
func (v Values) Count(key string) (n int64, ok bool) { return v.number(key, Count) }

// Duration is a length of time; ok as for USD.
func (v Values) Duration(key string) (d time.Duration, ok bool) {
	n, ok := v.number(key, Duration)
	return time.Duration(n) * time.Second, ok
}

// On says whether a Switch is on.
func (v Values) On(key string) bool { return v.get(key, Switch) == "on" }

// Choice is a Choice's value.
func (v Values) Choice(key string) string { return v.get(key, Choice) }

// Text is a Text's value, "" when it is not set.
func (v Values) Text(key string) string { return v.get(key, Text) }
