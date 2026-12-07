// Package password hashes and checks the passwords of personal accounts
// (Tutored learners, Briefed job seekers) in the format both apps already
// store, so every existing password verifies unchanged.
//
// The stored form is "<saltHex>:<hashHex>": a 16-byte random salt and the
// 64-byte scrypt key (N=16384, r=8, p=1) of the password's UTF-8 bytes, both
// as lower-case hex. These are Node's crypto.scrypt defaults, which the apps'
// TypeScript code used. The plain password is never stored or logged.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
	"unicode/utf16"

	"golang.org/x/crypto/scrypt"
)

const (
	// MinLength is the shortest new password. It applies to Hash only: an
	// older, shorter password still verifies.
	MinLength = 10
	// MaxLength is the longest password hashed or checked; it bounds the
	// scrypt input.
	MaxLength = 1024

	// DummyHash is well formed and never matches. Verify uses it in place of
	// a missing or malformed stored hash, so a sign-in for an address with no
	// account, or an account with no password, costs the same one scrypt.
	DummyHash = "00000000000000000000000000000000:" +
		"0000000000000000000000000000000000000000000000000000000000000000" +
		"0000000000000000000000000000000000000000000000000000000000000000"

	saltLen = 16
	keyLen  = 64
	costN   = 16384
	costR   = 8
	costP   = 1
)

// ErrLength is Hash's refusal of a password shorter than MinLength or longer
// than MaxLength.
var ErrLength = errors.New("password: length out of bounds")

// Len is the length the bounds count: UTF-16 code units, as the apps'
// TypeScript counted it (String.length), so the same password is accepted or
// refused as before.
func Len(plain string) int {
	n := 0
	for _, r := range plain {
		n += utf16.RuneLen(r)
	}
	return n
}

// Hash returns the stored form of a new password with a fresh random salt.
// It refuses a password outside the length bounds with ErrLength.
func Hash(plain string) (string, error) {
	if n := Len(plain); n < MinLength || n > MaxLength {
		return "", ErrLength
	}
	salt := make([]byte, saltLen)
	// crypto/rand.Read never returns an error since Go 1.24; it panics
	// instead if the system's source of randomness fails.
	_, _ = rand.Read(salt)
	key, err := derive(plain, salt)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(salt) + ":" + hex.EncodeToString(key), nil
}

// Verify reports whether plain is the password stored was made from. It
// compares in constant time and runs scrypt exactly once whatever stored
// holds: an empty or malformed stored hash is checked against DummyHash and
// never matches. The one case with no scrypt is a password longer than
// MaxLength, which says nothing about the account.
func Verify(plain, stored string) bool {
	if Len(plain) > MaxLength {
		return false
	}
	salt, want, ok := parse(stored)
	if !ok {
		salt, want, _ = parse(DummyHash)
	}
	got, err := derive(plain, salt)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1 && ok
}

func derive(plain string, salt []byte) ([]byte, error) {
	return scrypt.Key([]byte(plain), salt, costN, costR, costP, keyLen)
}

// parse splits a stored hash. The key must be 64 bytes; the salt may be any
// non-empty length, since it is only fed to scrypt.
func parse(stored string) (salt, key []byte, ok bool) {
	saltHex, keyHex, found := strings.Cut(stored, ":")
	if !found || len(saltHex) > 2*1024 {
		return nil, nil, false
	}
	salt, err := hex.DecodeString(saltHex)
	if err != nil || len(salt) == 0 {
		return nil, nil, false
	}
	key, err = hex.DecodeString(keyHex)
	if err != nil || len(key) != keyLen {
		return nil, nil, false
	}
	return salt, key, true
}
