package org_test

import (
	"errors"
	"testing"

	"github.com/more-than-code/product-kit/server/handle"
	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/org/orgtest"
	"github.com/more-than-code/product-kit/server/role"
)

func TestConverter(t *testing.T) {
	if _, err := org.NewConverter(nil, nil); err == nil {
		t.Error("NewConverter without a store = nil error")
	}
	m, ctx := &orgtest.MemStore{}, t.Context()
	names, err := handle.New(handle.Config{Store: &m.Names, SkipGitHub: true})
	if err != nil {
		t.Fatal(err)
	}
	c, err := org.NewConverter(m, names)
	if err != nil {
		t.Fatal(err)
	}
	id, err := m.Account(ctx, "ann", "ann")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]error{"": handle.ErrInvalid, "a--b": handle.ErrInvalid, "admin": handle.ErrUnavailable} {
		if _, _, err := c.Convert(ctx, handle.Ask{PersonID: "ann", OrgID: id, Name: name}); !errors.Is(err, want) {
			t.Errorf("Convert to %q = %v, want %v", name, err, want)
		}
	}
	if _, _, err := c.Convert(ctx, handle.Ask{PersonID: "ann", Name: "acme"}); err == nil {
		t.Error("Convert without an organization id = nil error")
	}
	if _, _, err := c.Convert(ctx, handle.Ask{PersonID: "bob", OrgID: id, Name: "acme"}); !errors.Is(err, handle.ErrNotOwner) {
		t.Errorf("somebody else's account = %v", err)
	}
	name, account, err := c.Convert(ctx, handle.Ask{PersonID: "ann", OrgID: id, Name: " Acme "})
	if err != nil || name != "acme" || account == "" || account == id {
		t.Fatalf("Convert = %q, %q, %v", name, account, err)
	}
	look(t, m, "ann", id, "acme", handle.Own)
	if _, _, err := c.Convert(ctx, handle.Ask{PersonID: "ann", OrgID: id, Name: "acme"}); !errors.Is(err, org.ErrNotAccount) {
		t.Errorf("Convert again = %v", err)
	}
}

// A verified name stays verified, and locked, also against the new account.
func TestConvertVerified(t *testing.T) {
	m, ctx := &orgtest.MemStore{}, t.Context()
	id, err := m.Account(ctx, "ann", "ann")
	if err != nil {
		t.Fatal(err)
	}
	proof := handle.Proof{Kind: handle.KindGitHub, Evidence: "7"}
	if err := m.Names.SetProof(ctx, id, "ann", proof); err != nil {
		t.Fatal(err)
	}
	account, err := m.Convert(ctx, "ann", id, "ann")
	if err != nil {
		t.Fatal(err)
	}
	if name, got, err := m.Names.Current(ctx, id); err != nil || name != "ann" || got != proof {
		t.Errorf("the organization's name = %q, %+v, %v", name, got, err)
	}
	if _, err := m.Names.StartTakeover(ctx, account, "ann", proof); !errors.Is(err, handle.ErrVerified) {
		t.Errorf("the new account takes the name = %v", err)
	}
}

func TestConvertFacts(t *testing.T) {
	for _, c := range []struct {
		f    org.ConvertFacts
		want error
	}{
		{org.ConvertFacts{PersonID: "ann", Role: role.Owner, AccountOf: "ann", Owned: org.MaxOwned - 1}, nil},
		{org.ConvertFacts{PersonID: "ann", Role: role.Owner, AccountOf: "ann", Owned: org.MaxOwned}, org.ErrLimit},
		{org.ConvertFacts{PersonID: "ann", Role: role.Owner, Owned: 1}, org.ErrNotAccount},
		{org.ConvertFacts{PersonID: "bob", Role: role.Owner, AccountOf: "ann", Owned: 1}, org.ErrForbidden}, // a second owner from before the rule
		{org.ConvertFacts{PersonID: "bob", Role: role.Admin, AccountOf: "ann"}, org.ErrForbidden},
		{org.ConvertFacts{PersonID: "bob"}, org.ErrForbidden},
	} {
		if err := c.f.Convert(); !errors.Is(err, c.want) {
			t.Errorf("%+v = %v, want %v", c.f, err, c.want)
		}
	}
}
