package authserver

import (
	"context"
	"time"
)

// Store is the product's storage: its tables, its SQL and its membership
// rules. Every method is one atomic step; the contract tests in
// authservertest check that against the product's real store.
//
// It receives SHA-256 hashes (token.Hash), never a plaintext token or code.
// R is what a grant reaches (organizations, projects): the kit passes it
// from Approve to IssueCode and never reads it.
type Store[R any] interface {
	// RegisterClient prunes expired codes and tokens and idle clients (no
	// live token and not used lately: RedeemCode and Rotate mark use; a
	// token with no expiry is live until it is revoked), then
	// stores c, unless maxPerHour clients registered in the last hour (all
	// addresses together): then it stores nothing and returns false.
	RegisterClient(ctx context.Context, c Client, maxPerHour int) (stored bool, err error)
	// Client returns a registered client, or nil when there is none.
	Client(ctx context.Context, id string) (*Client, error)
	// IssueCode stores a code for c.UserID reaching reach, valid for c.TTL.
	// It checks reach again (membership, limits) and refuses with an error
	// when the user may not have it; its errors pass through Approve
	// unchanged. The code and its reach are written together.
	IssueCode(ctx context.Context, c NewCode, reach R) error
	// Code returns a code without spending it, or nil when there is none.
	Code(ctx context.Context, codeHash []byte) (*Code, error)
	// RedeemCode spends the code and stores its grant's first token pair (or
	// with Config.SingleToken its only token, see NewPair), in one step. A
	// code already spent is Reused, and every token of its grant is revoked
	// in the same step, so of two concurrent redemptions exactly one is OK.
	// A spent code is Reused even after its lifetime, until it is pruned:
	// check used before expiry. An expired code is Expired; a user who lost
	// access to everything the code reaches is Gone; an unknown code is
	// Invalid. OK also marks the client as used, for RegisterClient's idle
	// pruning.
	RedeemCode(ctx context.Context, codeHash []byte, p NewPair) (Result, error)
	// Rotate spends a refresh token of clientID and stores the next pair of
	// its grant, in one step. A refresh token already spent is Reused, and
	// every token of its grant is revoked. Unknown, revoked, expired or
	// another client's is Invalid (Expired is read the same way). A user who
	// lost access is Gone, and the grant is revoked. OK carries the grant's
	// scopes, and also marks the client as used. Never called with
	// Config.SingleToken.
	Rotate(ctx context.Context, refreshHash []byte, clientID string, p NewPair) (Result, error)
}

// Revoker is an optional Store method. With it the server offers RFC 7009
// revocation (Revoke, and revocation_endpoint in the metadata).
// Config.SingleToken requires it.
type Revoker interface {
	// RevokeToken revokes the grant of a live or spent access or refresh
	// token, by hash, when clientID is empty or is the token's client: every
	// token of the grant stops working, in one atomic step. It returns OK
	// when it revoked a grant (UserID and GrantID for Event, which may be
	// empty). An unknown token or another client's does nothing and is
	// Invalid, with no error.
	RevokeToken(ctx context.Context, tokenHash []byte, clientID string) (Result, error)
}

// Client is a registered OAuth client. Every client is public (PKCE, no
// secret).
type Client struct {
	ID           string
	Name         string
	RedirectURIs []string
	CreatedAt    time.Time
}

// NewCode is an authorization code to store.
type NewCode struct {
	Hash                   []byte
	ClientID, UserID       string
	Scopes                 []string
	RedirectURI, Challenge string
	TTL                    time.Duration
}

// Code is a stored authorization code, as Code reads it.
type Code struct {
	ClientID, RedirectURI, Challenge string
	Scopes                           []string
	Expired, Used                    bool
}

// NewPair is a freshly minted access and refresh token, as hashes, with
// their lifetimes.
//
// With Config.SingleToken it is one token: RefreshHash is nil and RefreshTTL
// is 0. AccessTTL is Config.TokenTTL: above 0 the token expires that long
// after RedeemCode, and 0 means it has no expiry. Tell the two forms apart by
// RefreshHash, never by the lifetime: with a RefreshHash, a lifetime of 0
// means already expired. Store no refresh hash for a single token (NULL, not
// an empty value, which a unique index would refuse the second time).
type NewPair struct {
	AccessHash, RefreshHash []byte
	AccessTTL, RefreshTTL   time.Duration
}

// Outcome is what presenting a code or a refresh token led to.
type Outcome int

const (
	Invalid Outcome = iota // unknown, revoked, or another client's (the zero value refuses)
	OK
	Expired
	Reused // spent before: the grant is now revoked
	Gone   // the user no longer has access to anything the grant covers
)

func (o Outcome) String() string {
	switch o {
	case OK:
		return "ok"
	case Expired:
		return "expired"
	case Reused:
		return "reused"
	case Gone:
		return "gone"
	}
	return "invalid"
}

// Result is the outcome of RedeemCode, Rotate or RevokeToken.
type Result struct {
	Outcome Outcome
	Scopes  []string // Rotate, OK: the grant's scopes
	UserID  string   // for Event; may be empty
	GrantID string   // the token family, for Event; may be empty
	// Extra are more fields for the token answer, such as the name of the
	// project the grant reaches (RedeemCode and Rotate, OK). The client's
	// server reads them, so put in only what the approving user agreed to
	// share. A standard field's name (access_token, expires_in, scope and so
	// on, in any letter case) is left out.
	Extra map[string]string
}
