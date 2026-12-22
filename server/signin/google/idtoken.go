package google

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/more-than-code/product-kit/server/account"
)

// maxIDToken bounds the token Verify parses; Google's are under 2 KB.
const maxIDToken = 8192

// VerifierConfig is what a product sets to accept Google sign-in from its
// own iPhone and Android apps. None of it is secret.
type VerifierConfig struct {
	// ClientID is the product's web client id, the one the apps give
	// Google's SDK as the server client id: the ID token's audience.
	ClientID string
	// AppClientIDs are the product's own iPhone and Android client ids. The
	// token's authorized party (azp), the app that asked for it, must be one
	// of them. The web client id is not one.
	AppClientIDs []string
	// Issuer is the OpenID issuer; empty means Issuer (Google). Tests set a
	// fake one.
	Issuer string
	// HTTPClient talks to the issuer; nil means a client with a 10 second
	// timeout.
	HTTPClient *http.Client
	// Now is the clock for the token's expiry; nil means time.Now.
	Now func() time.Time
}

// Verifier checks the ID tokens that a product's native apps get from
// Google's SDK and post to its API. The redirect flow (Handshake) does not
// use it. It is safe for concurrent use; keep one, since it caches Google's
// keys.
type Verifier struct {
	c VerifierConfig

	mu   sync.Mutex
	keys *oidc.RemoteKeySet
}

// NewVerifier checks c and returns a Verifier. It does not contact Google:
// the discovery document and the keys are read on first use and kept, and the
// keys are read again when a token names one not seen before.
func NewVerifier(c VerifierConfig) (*Verifier, error) {
	if c.ClientID == "" {
		return nil, errors.New("google: ClientID is required")
	}
	if len(c.AppClientIDs) == 0 {
		return nil, errors.New("google: AppClientIDs is required")
	}
	for _, id := range c.AppClientIDs {
		if id == "" || strings.TrimSpace(id) != id {
			return nil, errors.New("google: each of AppClientIDs must be one client id, with no spaces around it")
		}
		if id == c.ClientID {
			return nil, errors.New("google: AppClientIDs must not hold ClientID, the web client")
		}
	}
	c.AppClientIDs = slices.Clone(c.AppClientIDs)
	if c.Issuer == "" {
		c.Issuer = Issuer
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: httpWait}
	}
	return &Verifier{c: c}, nil
}

// Verify checks an ID token from one of the product's apps: Google's
// signature (RS256), issuer, audience, expiry, authorized party and subject.
// It returns the same identity as Callback, for account.SignInWithIdentity;
// as there, an address Google has not verified is reported (EmailVerified),
// not refused.
//
// Errors: ErrToken when the token is not valid for this product, and
// ErrUnavailable when Google's discovery document or keys could not be read,
// so the token was not judged. Neither carries the token.
//
// There is no nonce check: a token works for whoever holds it until it
// expires (an hour), so take it only over HTTPS and never log it. Rate limit
// the route per address: a token naming an unknown key makes Verify read
// Google's keys again.
func (v *Verifier) Verify(ctx context.Context, rawIDToken string) (account.Identity, error) {
	if rawIDToken == "" || len(rawIDToken) > maxIDToken {
		return account.Identity{}, ErrToken
	}
	remote, err := v.keySet(ctx)
	if err != nil {
		return account.Identity{}, ErrUnavailable
	}
	keys := &callKeys{remote: remote}
	idt, err := oidc.NewVerifier(v.c.Issuer, keys, &oidc.Config{ClientID: v.c.ClientID, Now: v.c.Now}).Verify(ctx, rawIDToken)
	if keys.unread {
		return account.Identity{}, ErrUnavailable
	}
	if err != nil {
		return account.Identity{}, ErrToken
	}
	var cl struct {
		AuthorizedParty string `json:"azp"`
	}
	if err := idt.Claims(&cl); err != nil || !slices.Contains(v.c.AppClientIDs, cl.AuthorizedParty) {
		return account.Identity{}, ErrToken
	}
	return identity(idt)
}

// keySet returns Google's keys, found through the discovery document. The
// lock is not held while reading it, so a slow answer does not queue the
// other sign-ins behind it.
func (v *Verifier) keySet(ctx context.Context) (*oidc.RemoteKeySet, error) {
	v.mu.Lock()
	keys := v.keys
	v.mu.Unlock()
	if keys != nil {
		return keys, nil
	}
	p, err := oidc.NewProvider(oidc.ClientContext(ctx, v.c.HTTPClient), v.c.Issuer)
	if err != nil {
		return nil, err
	}
	var meta struct {
		JWKS string `json:"jwks_uri"`
	}
	if err := p.Claims(&meta); err != nil {
		return nil, err
	}
	if meta.JWKS == "" {
		return nil, errors.New("google: the discovery document has no jwks_uri")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.keys == nil {
		// Not the request's context: the keys outlive it.
		v.keys = oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), v.c.HTTPClient), meta.JWKS)
	}
	return v.keys, nil
}

// callKeys is the key set for one Verify. It notes when the keys could not be
// read, which oidc's Verify reports like a bad signature.
type callKeys struct {
	remote *oidc.RemoteKeySet
	unread bool
}

func (k *callKeys) VerifySignature(ctx context.Context, jwt string) ([]byte, error) {
	payload, err := k.remote.VerifySignature(ctx, jwt)
	// RemoteKeySet wraps the cause when it could not fetch the keys; a
	// signature that no key matches is a bare error.
	k.unread = errors.Unwrap(err) != nil
	return payload, err
}
