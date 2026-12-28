package org

import (
	"context"
	"errors"

	"github.com/more-than-code/product-kit/server/handle"
	"github.com/more-than-code/product-kit/server/role"
)

// ToolConvert is the MCP tool that turns an account into an organization, named the same in every product.
const ToolConvert = "turn_account_into_org"

// ErrNotAccount refuses to turn an organization into one: it is no account, or no longer.
var ErrNotAccount = errors.New("org: this is an organization already")

// CodeNotAccount is its refusal code, the same in every product.
const CodeNotAccount = "not_personal_org"

// ConvertFacts are what a ConvertStore reads, with the person and then the organization locked.
type ConvertFacts struct {
	PersonID string
	// Role is the person's role in the organization, "" for none.
	Role string
	// AccountOf is the person whose account it is, "" for any other organization.
	AccountOf string
	// Owned is how many organizations the person owns, this one included.
	Owned int
}

// Convert says whether the person may turn the organization, their account, into an ordinary one. They
// own one more after it, so the limit is that of making one.
func (f ConvertFacts) Convert() error {
	switch {
	case f.Role != role.Owner:
		return ErrForbidden
	case f.AccountOf == "":
		return ErrNotAccount
	case f.AccountOf != f.PersonID:
		return ErrForbidden
	case f.Owned >= MaxOwned:
		return ErrLimit
	}
	return nil
}

// ConvertStore is the product's storage for turning an account into an organization.
// orgtest.RunConvert checks a real store.
type ConvertStore interface {
	// Convert makes the person's account an ordinary organization with this name, and makes the person
	// a new account without a name, whose id it returns. All of it is one transaction, and a refusal
	// changes nothing.
	//
	// It locks the person and then the organization, reads the ConvertFacts and returns the error of
	// ConvertFacts.Convert, if any; an organization that does not exist is ErrForbidden. Then it does
	// what handle.Store's Rename does, with its refusals; the name it has already is one it can keep.
	// Then it takes the personal mark off. The organization keeps its id, its owner and every row that
	// points to it, so whatever is in it stays where it is and works on.
	Convert(ctx context.Context, personID, orgID, name string) (accountID string, err error)
}

// Converter turns an account into an organization, which is how a person shares what is in their
// account. Safe for concurrent use.
type Converter struct {
	store ConvertStore
	names *handle.Service
}

// NewConverter returns a Converter over the product's ConvertStore and its names.
func NewConverter(store ConvertStore, names *handle.Service) (*Converter, error) {
	if store == nil || names == nil {
		return nil, errors.New("org: a ConvertStore and the names are required")
	}
	return &Converter{store, names}, nil
}

// Convert turns a.OrgID, the account of a.PersonID, into an organization named a.Name, and returns the
// name as stored and the person's new, empty account. Take a slot of handle.CheckRule first.
//
// Names keep the rules of server/handle: the account's names stay the organization's own, so links
// with them go on working, and the new account has none until the person picks one. A proof of a
// handle.Verifier stays with its name: it says that the name is the owner's, who is the same person,
// and it is checked again as before.
func (c *Converter) Convert(ctx context.Context, a handle.Ask) (name, accountID string, err error) {
	if a.OrgID == "" {
		return "", "", errors.New("org: Convert needs the account's organization id")
	}
	name, err = c.names.Check(ctx, a)
	if err != nil {
		return "", "", err
	}
	accountID, err = c.store.Convert(ctx, a.PersonID, a.OrgID, name)
	if err != nil {
		return "", "", err
	}
	return name, accountID, nil
}
