// Package signup is the rule for who may make a new account in a product: people with an invitation,
// anyone (with a cap on new accounts a day if wanted), or nobody. It does not depend on how people
// sign in.
//
// A person who already has an account always gets in; the rule is never asked about them.
//
// The rule is a row in the product's database, so an operator changes it on a page or with a command
// and it holds from the next sign-up, with no restart. The product's own sign-in makes the account, in
// one transaction:
//
//  1. Find the person by the identity the sign-in proved. Found: sign them in, and stop here.
//  2. Lock the rule's row and read it, in a statement of its own. Then take the time, once.
//  3. Look for the person again: another request may have made the account in between.
//  4. Fill in Facts and ask Check. Refused: roll back, so nothing is stored about the person.
//  5. Make the account, with that same time as when it was made.
//
// The lock is what keeps the cap: two sign-ups at one moment cannot both take the last place. For that
// the transaction runs at read committed, Postgres's default: the count then sees the accounts that
// earlier holders of the lock made. At repeatable read it does not, and the cap breaks even with the
// lock. The one time matters around midnight UTC: a sign-up that waited for the lock must be counted
// and stored in the same day, which now() in SQL, the transaction's start, does not give.
// signuptest.Run checks a product's sign-in against these rules.
package signup

import (
	"errors"
	"net/http"
	"time"
)

// Mode is who may make a new account.
type Mode string

const (
	Invited Mode = "invited" // only people with an invitation
	Open    Mode = "open"    // anyone
	Closed  Mode = "closed"  // nobody, also with an invitation
)

// Rule is the product's setting.
type Rule struct {
	Mode Mode
	// PerDay is how many new accounts a UTC day may bring while the mode is Open, 0 for no cap. All of
	// that day's new accounts count, also invited ones and those made before a change of the rule.
	PerDay int
}

// Validate refuses a rule that means nothing. Call it before storing one.
func (r Rule) Validate() error {
	switch r.Mode {
	case Invited, Open, Closed:
	default:
		return errors.New("signup: the mode is invited, open or closed")
	}
	if r.PerDay < 0 {
		return errors.New("signup: the accounts a day cannot be negative")
	}
	return nil
}

// Facts is what the product knows when a person without an account signs in, read in the transaction
// that makes the account.
type Facts struct {
	Rule Rule
	// Invited: the person has an invitation, matched on the identity the sign-in proved (a GitHub id, a
	// verified address), never on a login. What an invitation is, the product says. A person the
	// operators' setting names counts as invited (operator.Service.Named).
	Invited bool
	// Today is how many accounts were made since Day(now), now being the time taken after the lock.
	// Needed only for a Rule with a PerDay.
	Today int
}

// The refusals. The product words them; none says anything about another account.
var (
	ErrInviteOnly = errors.New("signup: new accounts are by invitation")
	ErrClosed     = errors.New("signup: no new accounts")
	ErrFull       = errors.New("signup: today's places are taken")
)

// Check is nil when the person may have an account, else the refusal. A rule that does not Validate is
// an error of its own, and nobody gets in.
func (f Facts) Check() error {
	if err := f.Rule.Validate(); err != nil {
		return err
	}
	switch {
	case f.Rule.Mode == Closed:
		return ErrClosed
	case f.Rule.Mode == Invited && !f.Invited:
		return ErrInviteOnly
	case f.Rule.Mode == Open && f.Rule.PerDay > 0 && f.Today >= f.Rule.PerDay:
		return ErrFull
	}
	return nil
}

// Day is the start of now's day in UTC, from which Facts.Today counts.
func Day(now time.Time) time.Time {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// The refusal codes, the same in every product.
const (
	CodeInviteOnly = "signup_invite_only"
	CodeClosed     = "signup_closed"
	CodeFull       = "signup_full"
)

// Status is the HTTP status and error code for a refusal of this package; ok is false for any other
// error, which is the server's own fault (a 500). A callback that redirects uses the code alone.
func Status(err error) (status int, code string, ok bool) {
	switch {
	case errors.Is(err, ErrInviteOnly):
		return http.StatusForbidden, CodeInviteOnly, true
	case errors.Is(err, ErrClosed):
		return http.StatusForbidden, CodeClosed, true
	case errors.Is(err, ErrFull):
		return http.StatusForbidden, CodeFull, true
	}
	return 0, "", false
}
