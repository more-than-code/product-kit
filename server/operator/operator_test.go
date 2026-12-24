package operator_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/more-than-code/product-kit/server/operator"
	"github.com/more-than-code/product-kit/server/operator/operatortest"
)

func TestParseIdentities(t *testing.T) {
	for in, want := range map[string][]operator.Identity{
		"":               nil,
		"  ":             nil,
		"github:1234567": {{Provider: "github", Subject: "1234567"}},
		" github:12 , google:104857600123456789012 ": {{Provider: "github", Subject: "12"}, {Provider: "google", Subject: "104857600123456789012"}},
		"okta:00u1a|b.c-d_e":                         {{Provider: "okta", Subject: "00u1a|b.c-d_e"}},
	} {
		if got, err := operator.ParseIdentities(in); err != nil || !slices.Equal(got, want) {
			t.Errorf("ParseIdentities(%q) = %v, %v, want %v", in, got, err, want)
		}
	}
	for _, in := range []string{
		"alice", "github:", ":123", "github", "github:alice", "github:007", "github:0", "github:-1", "github:1 2",
		"google:owner@example.com", "okta:owner@example.com", "owner@example.com", "GitHub:12",
		"github:12,", ",github:12", "github:12,,google:3", "github:12;google:3", "github:" + strings.Repeat("9", 31),
	} {
		got, err := operator.ParseIdentities(in)
		if err == nil || got != nil {
			t.Errorf("ParseIdentities(%q) = %v, %v, want an error", in, got, err)
		} else if strings.Contains(err.Error(), "alice") || strings.Contains(err.Error(), "owner@") {
			t.Errorf("the error repeats the setting: %v", err)
		}
	}
}

func TestNew(t *testing.T) {
	if _, err := operator.New(nil, nil); err == nil {
		t.Error("New without a Store")
	}
	if _, err := operator.New(&operatortest.MemStore{}, []operator.Identity{{Provider: "github", Subject: "alice"}}); err == nil {
		t.Error("New took a login")
	}
	if _, err := operator.New(&operatortest.MemStore{}, nil); err != nil {
		t.Errorf("New with nobody named: %v", err)
	}
}

func TestSignedIn(t *testing.T) {
	ctx := t.Context()
	people := &operatortest.MemStore{}
	named := []operator.Identity{{Provider: "github", Subject: "12"}, {Provider: "google", Subject: "34"}}
	ops, err := operator.New(people, named)
	if err != nil {
		t.Fatal(err)
	}
	named[0].Subject = "99" // the caller's slice is its own

	if !ops.Named(operator.Identity{Provider: "github", Subject: "12"}) || ops.Named(operator.Identity{Provider: "github", Subject: "99"}) || ops.Named(operator.Identity{}) {
		t.Error("Named does not follow the setting")
	}

	signIn := func(person string, id operator.Identity, want bool) {
		t.Helper()
		if err := ops.SignedIn(ctx, person, id); err != nil {
			t.Fatalf("SignedIn: %v", err)
		}
		if is, err := ops.Is(ctx, person); err != nil || is != want {
			t.Errorf("after signing in as %v, Is = %v, %v, want %v", id, is, err, want)
		}
		if err := ops.Check(ctx, person); errors.Is(err, operator.ErrNotOperator) == want {
			t.Errorf("after signing in as %v, Check = %v", id, err)
		}
	}
	for _, id := range []operator.Identity{
		{Provider: "github", Subject: "34"}, // the other provider's number
		{Provider: "google", Subject: "12"},
		{Provider: "github", Subject: "99"},
		{Provider: "github", Subject: "1"},
		{Provider: "github"},
		{},
	} {
		signIn(people.NewPerson(), id, false)
	}
	alice, bob := people.NewPerson(), people.NewPerson()
	signIn(alice, operator.Identity{Provider: "github", Subject: "12"}, true)
	signIn(bob, operator.Identity{Provider: "google", Subject: "34"}, true)
	signIn(alice, operator.Identity{Provider: "github", Subject: "7"}, true) // another identity takes nothing away

	if err := people.TakeAway(ctx, alice); err != nil {
		t.Fatal(err)
	}
	signIn(alice, operator.Identity{Provider: "github", Subject: "12"}, false)

	if err := ops.SignedIn(ctx, "", operator.Identity{Provider: "github", Subject: "12"}); err != nil {
		t.Errorf("SignedIn of nobody: %v", err)
	}
	if err := ops.Check(ctx, ""); !errors.Is(err, operator.ErrNotOperator) {
		t.Errorf("Check of nobody = %v", err)
	}
}

// broken is a database that is down, and answers true beside its error.
type broken struct{}

var errDown = errors.New("down")

func (broken) Grant(context.Context, string) (bool, error) { return true, errDown }
func (broken) Is(context.Context, string) (bool, error)    { return true, errDown }

func TestStoreDown(t *testing.T) {
	id := operator.Identity{Provider: "github", Subject: "12"}
	ops, err := operator.New(broken{}, []operator.Identity{id})
	if err != nil {
		t.Fatal(err)
	}
	if err := ops.SignedIn(t.Context(), "p", id); !errors.Is(err, errDown) {
		t.Errorf("SignedIn = %v", err)
	}
	if err := ops.Check(t.Context(), "p"); !errors.Is(err, errDown) || errors.Is(err, operator.ErrNotOperator) {
		t.Errorf("Check = %v", err)
	}
	if is, err := ops.Is(t.Context(), "p"); is || !errors.Is(err, errDown) {
		t.Errorf("Is = %v, %v; want false beside the error", is, err)
	}
}

func TestStatus(t *testing.T) {
	if status, code, ok := operator.Status(fmt.Errorf("x: %w", operator.ErrNotOperator)); status != 403 || code != "forbidden" || !ok {
		t.Errorf("Status(ErrNotOperator) = %d %q %v", status, code, ok)
	}
	for _, err := range []error{nil, errDown} {
		if _, _, ok := operator.Status(err); ok {
			t.Errorf("Status(%v) is a refusal", err)
		}
	}
}
