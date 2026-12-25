package owner_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/more-than-code/product-kit/server/owner"
)

var errDown = errors.New("down")

func TestChecks(t *testing.T) {
	const alex = "usr_alex"
	reads := func(_ context.Context, id string) (bool, error) { return id == alex, nil }
	// down answers true beside its error, and everyone says that nobody is an account.
	down := func(context.Context, string) (bool, error) { return true, errDown }
	everyone := func(context.Context, string) (bool, error) { return true, nil }

	for name, c := range map[string]struct {
		lookup          owner.Lookup
		account         string
		is              bool
		isErr           error
		check, notOwner error
	}{
		"the owner":          {reads, alex, true, nil, nil, owner.ErrIsOwner},
		"someone else":       {reads, "usr_mira", false, nil, owner.ErrNotOwner, nil},
		"nobody":             {everyone, "", false, nil, owner.ErrNotOwner, nil},
		"the database down":  {down, alex, false, errDown, errDown, errDown},
		"down, someone else": {down, "usr_mira", false, errDown, errDown, errDown},
	} {
		t.Run(name, func(t *testing.T) {
			if is, err := c.lookup.Is(t.Context(), c.account); is != c.is || !errors.Is(err, c.isErr) {
				t.Errorf("Is = %v, %v, want %v, %v", is, err, c.is, c.isErr)
			}
			if err := c.lookup.Check(t.Context(), c.account); !errors.Is(err, c.check) {
				t.Errorf("Check = %v, want %v", err, c.check)
			}
			if err := c.lookup.CheckNotOwner(t.Context(), c.account); !errors.Is(err, c.notOwner) {
				t.Errorf("CheckNotOwner = %v, want %v", err, c.notOwner)
			}
		})
	}
}

func TestStatus(t *testing.T) {
	for err, want := range map[error]struct {
		status int
		code   string
	}{
		owner.ErrNotOwner: {404, "not_found"},
		owner.ErrIsOwner:  {409, "account_owns_product"},
	} {
		if status, code, ok := owner.Status(fmt.Errorf("x: %w", err)); status != want.status || code != want.code || !ok {
			t.Errorf("Status(%v) = %d %q %v, want %d %q", err, status, code, ok, want.status, want.code)
		}
	}
	for _, err := range []error{nil, errDown} {
		if _, _, ok := owner.Status(err); ok {
			t.Errorf("Status(%v) is a refusal", err)
		}
	}
}
