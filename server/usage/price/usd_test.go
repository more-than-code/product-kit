package price

import (
	"errors"
	"testing"
)

func TestParseUSD(t *testing.T) {
	for s, want := range map[string]int64{
		"5": 5_000_000, "2.50": 2_500_000, "$2.5": 2_500_000, " 0.03\n": 30_000, "0": 0, "0.000001": 1,
		"1000000": 1_000_000_000_000, "007": 7_000_000,
	} {
		if got, err := ParseUSD(s); err != nil || got != want {
			t.Errorf("%q: %d, %v", s, got, err)
		}
	}
	for _, s := range []string{
		"", " ", "$", ".", ".5", "5.", "-1", "+1", "5,00", "5,000", "1e3", "0x5", "NaN", "Inf", "1_000", "1.2.3", "$$5", "5 USD",
		"5 0", "0.0000001", "1000000.01", "1000001", "99999999999999999999", "٥",
	} {
		if got, err := ParseUSD(s); !errors.Is(err, ErrUSD) || got != 0 {
			t.Errorf("%q: %d, %v", s, got, err)
		}
	}
}
