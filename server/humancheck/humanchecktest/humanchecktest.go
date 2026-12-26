// Package humanchecktest has checkers for tests and local development, which ask
// nobody.
package humanchecktest

import (
	"context"
	"errors"

	"github.com/more-than-code/product-kit/server/humancheck"
)

type answer struct {
	passed bool
	err    error
}

func (a answer) Check(_ context.Context, _, token string) (bool, error) {
	return a.passed && token != "", a.err
}

// Passes is a Checker that passes every token but an empty one.
func Passes() humancheck.Checker { return answer{passed: true} }

// Fails is a Checker that passes no token.
func Fails() humancheck.Checker { return answer{} }

// Unavailable is a Checker that cannot ask.
func Unavailable() humancheck.Checker {
	return answer{err: errors.New("humanchecktest: the check is unavailable")}
}
