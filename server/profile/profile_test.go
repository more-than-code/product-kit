package profile

import (
	"errors"
	"strings"
	"testing"
)

func TestName(t *testing.T) {
	emoji := "\U0001f600" // two units in a browser
	for raw, want := range map[string]string{
		"Ada":                                  "Ada",
		" \t\u00a0Ada Lovelace\ufeff\n":        "Ada Lovelace",
		"李":                                    "李",
		"O'Neil-Smith, Jr.":                    "O'Neil-Smith, Jr.",
		"\u05d3\u05d5\u05d3":                   "\u05d3\u05d5\u05d3",
		"<b>Ada</b>":                           "<b>Ada</b>", // text, which the page escapes
		"\U0001f469\u200d\U0001f52c":           "\U0001f469\u200d\U0001f52c",
		"\u0645\u06cc\u200c\u062e":             "\u0645\u06cc\u200c\u062e",
		strings.Repeat("a", 100):               strings.Repeat("a", 100),
		strings.Repeat("é", 100):               strings.Repeat("é", 100),
		strings.Repeat(emoji, 50):              strings.Repeat(emoji, 50),
		"  " + strings.Repeat("a", 100) + "  ": strings.Repeat("a", 100),
	} {
		if got, err := Name(raw); err != nil || got != want {
			t.Errorf("Name(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{
		"", "   ", "\n", strings.Repeat("a", 101), strings.Repeat(emoji, 50) + "a",
		"a\nb", "a\tb", "a\x00b", "a\x7fb", "a\u0085b", "a\u2028b", "a\u2029b",
		"a\u202eb", "a\u202ab", "a\u2066b", "a\u2069b",
		"a\u200eb", "a\u200fb", "a\u061cb", "a\u200bb", "a\u2060b", "a\ufeffb", "a\u00adb", "a\U000e0061b",
		"\u200b", "\u200d\u2060", "\u3164", "\u115f\u1160", "\uffa0", "\u2800", "\u0301", "\ufe0f", "\ue000",
		"a\xffb",
	} {
		if got, err := Name(raw); !errors.Is(err, ErrName) || got != "" {
			t.Errorf("Name(%q) = %q, %v; want a refusal", raw, got, err)
		}
	}
}
