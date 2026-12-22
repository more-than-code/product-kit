package live_test

import (
	"strings"
	"testing"

	"github.com/more-than-code/product-kit/server/live"
)

func TestTopicNames(t *testing.T) {
	if _, err := live.NewTopics([]byte("short")); err == nil {
		t.Fatal("a short secret was accepted")
	}
	a, err := live.NewTopics([]byte(strings.Repeat("a", 32)))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := live.NewTopics([]byte(strings.Repeat("b", 32)))
	name := a.Name("chat", "7", "home")
	if len(name) != 43 || name != a.Name("chat", "7", "home") {
		t.Fatalf("name %q", name)
	}
	for _, other := range []string{a.Name("chat", "7h", "ome"), a.Name("chat", "7"), a.Name("chat7", "home"), b.Name("chat", "7", "home")} {
		if other == name {
			t.Fatal("two topics share a name")
		}
	}
}
