// Package token mints and checks the bearer secrets the products issue: API
// tokens, ingest tokens, invite tokens and session ids.
//
// A token is an optional prefix followed by 32 random bytes as unpadded
// base64url (43 characters). The prefix says what kind of token it is and
// lets secret scanners find a leaked one. Only the token's SHA-256 is stored;
// the plain value is shown once and never logged. A 256-bit random token
// needs no salt or slow hash.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

const (
	// Bytes is the entropy of every token: 256 bits.
	Bytes = 32
	// EncodedLen is the length of a token without its prefix.
	EncodedLen = 43
)

var encoding = base64.RawURLEncoding.Strict()

// New returns prefix followed by 32 random bytes as unpadded base64url, for
// example New("dd_ing_"). An empty prefix is allowed (session ids).
func New(prefix string) string {
	b := make([]byte, Bytes)
	// crypto/rand.Read never returns an error since Go 1.24; it panics
	// instead if the system's source of randomness fails.
	_, _ = rand.Read(b)
	return prefix + encoding.EncodeToString(b)
}

// NewHashed returns a new token, as New does, and its Hash.
func NewHashed(prefix string) (plain string, hash []byte) {
	plain = New(prefix)
	return plain, Hash(plain)
}

// Hash is the stored form of a token as raw bytes: the SHA-256 of the whole
// token string, prefix included.
func Hash(plain string) []byte {
	sum := sha256.Sum256([]byte(plain))
	return sum[:]
}

// HashHex is Hash as lower-case hex, for stores that keep it as text.
func HashHex(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// Equal compares two hashes in constant time. Empty or different-length
// values are never equal.
func Equal(a, b []byte) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare(a, b) == 1
}

// HasPrefix reports whether plain starts with a non-empty prefix. It is a
// routing hint (which kind of token is this?), never an authentication check.
func HasPrefix(plain, prefix string) bool {
	return prefix != "" && strings.HasPrefix(plain, prefix)
}

// WellFormed reports whether t has the shape of a token with one of the given
// prefixes, so that a malformed value is refused before any store lookup.
// With no prefixes, t must have no prefix. It does not say the token exists.
func WellFormed(t string, prefixes ...string) bool {
	if len(prefixes) == 0 {
		return wellFormedBody(t)
	}
	for _, p := range prefixes {
		if p != "" && strings.HasPrefix(t, p) && wellFormedBody(t[len(p):]) {
			return true
		}
	}
	return false
}

func wellFormedBody(body string) bool {
	if len(body) != EncodedLen {
		return false
	}
	_, err := encoding.DecodeString(body)
	return err == nil
}
