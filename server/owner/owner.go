// Package owner says which one account owns the product itself: the person who runs it, and the only
// one who sees its Users page.
//
// The owner is one row in the product's own database, and the database refuses a second. It is set by
// hand, with one SQL statement that names the account's id. No route, page, tool, setting or sign-in
// sets or moves it. It is not an organization role, and not an operator (server/operator): those are
// the product's staff, and there can be several.
//
// The product owns the column, its index and its SQL (a Lookup, checked by ownertest.Run), the list
// route and the page.
package owner

import (
	"context"
	"errors"
	"net/http"
)

var (
	// ErrNotOwner refuses anyone but the owner. It is answered as an address that does not exist, so
	// nobody else learns that there is something to see.
	ErrNotOwner = errors.New("owner: only the product's owner may do this")

	// ErrIsOwner refuses to block or delete the owner's account.
	ErrIsOwner = errors.New("owner: this account owns the product; move the ownership first")
)

// The refusal codes, the same in every product.
const (
	CodeNotOwner = "not_found"
	CodeIsOwner  = "account_owns_product"
)

// ListMax is how many accounts a Users list holds at most, the newest first. The page searches and
// sorts what it gets, so no name or email lands in an address or a log.
const ListMax = 1000

// Status is the HTTP status and error code for a refusal of this package; ok is false for any other
// error, which is the server's own fault (a 500).
func Status(err error) (status int, code string, ok bool) {
	switch {
	case errors.Is(err, ErrNotOwner):
		return http.StatusNotFound, CodeNotOwner, true
	case errors.Is(err, ErrIsOwner):
		return http.StatusConflict, CodeIsOwner, true
	}
	return 0, "", false
}

// Lookup reads from the product's table whether an account is the owner. It reads the database each
// time, never a session or a cache, and answers false for an account that does not exist.
// ownertest.Run checks a real one, and that its database allows only one owner.
type Lookup func(ctx context.Context, accountID string) (bool, error)

// Is reports whether the account is the owner now, for the answer about the signed-in person.
// accountID is that person's, and "" is nobody. It is false beside any error.
func (l Lookup) Is(ctx context.Context, accountID string) (bool, error) {
	if accountID == "" {
		return false, nil
	}
	is, err := l(ctx, accountID)
	return is && err == nil, err
}

// Check is nil for the owner and ErrNotOwner for anyone else. Call it first in every route of the
// owner's, before anything is read. Any other error means the owner could not be read, and the
// request must not go on.
func (l Lookup) Check(ctx context.Context, accountID string) error {
	is, err := l.Is(ctx, accountID)
	if err == nil && !is {
		err = ErrNotOwner
	}
	return err
}

// CheckNotOwner is ErrIsOwner for the owner and nil for anyone else. Call it before an account is
// blocked or deleted, whoever asks, the owner too: the product would be left with no owner.
func (l Lookup) CheckNotOwner(ctx context.Context, accountID string) error {
	is, err := l.Is(ctx, accountID)
	if err == nil && is {
		err = ErrIsOwner
	}
	return err
}
