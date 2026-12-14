package release

import (
	"os"
	"testing"
)

// The kit's own release notes (DD 7hvd) are in the format this package reads.
func TestKitChangelog(t *testing.T) {
	b, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(string(b)); err != nil {
		t.Fatalf("server/CHANGELOG.md: %v", err)
	}
}
