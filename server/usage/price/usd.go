package price

import (
	"errors"
	"strconv"
	"strings"
)

// MaxUSD is the largest amount ParseUSD takes, in dollars.
const MaxUSD = 1_000_000

// ErrUSD is ParseUSD's error. It does not hold the text.
var ErrUSD = errors.New(`price: not an amount in US dollars such as "5" or "2.50"`)

// ParseUSD reads an amount in US dollars that a person set, such as "5", "2.50"
// or "$2.50", as micro-USD. It takes digits and at most one point with one to six
// digits after it, up to MaxUSD: no sign, no comma, no exponent, so that a slip
// is an error and never another amount. 0 is an amount; no text is an error.
func ParseUSD(s string) (microUSD int64, err error) {
	dollars, part, point := strings.Cut(strings.TrimPrefix(strings.TrimSpace(s), "$"), ".")
	if !digits(dollars, len("1000000")) || point && !digits(part, 6) {
		return 0, ErrUSD
	}
	n, err := strconv.ParseInt(dollars+part+strings.Repeat("0", 6-len(part)), 10, 64)
	if err != nil || n > MaxUSD*1_000_000 {
		return 0, ErrUSD
	}
	return n, nil
}

func digits(s string, most int) bool {
	return s != "" && len(s) <= most && strings.Trim(s, "0123456789") == ""
}
