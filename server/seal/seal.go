// Package seal keeps a secret the product must read back (another service's
// token) unreadable in its database: AES-256-GCM under a key from the
// product's environment. A secret the product only checks (its own tokens,
// passwords) is hashed instead; see server/token and server/password.
//
// The sealed form is text, "v1.<key id>.<base64url>". The key id lets the key
// change: the first key seals, every listed key opens. No error of this
// package holds a key, a sealed value or a secret.
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// KeyBytes is a key's length: AES-256.
const KeyBytes = 32

const version = "v1"

// ErrOpen is every failure of Open: another or unknown key, another binding,
// or a changed or malformed value.
var ErrOpen = errors.New("seal: value does not open")

var keyIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// Box seals and opens. Safe for concurrent use.
type Box struct {
	current string
	// Each AEAD holds its key behind a pointer, so printing a Box shows
	// addresses and never key bytes.
	keys map[string]cipher.AEAD
}

// Parse reads the keys from one setting: "<id>:<key>", more of them separated
// by commas. A key is 32 random bytes in base64 (openssl rand -base64 32),
// standard or URL alphabet, padded or not. The first key seals; the others
// only open what they sealed.
//
// To change the key, put a new one in front under a new id and keep the old
// one until every value it sealed has been opened and sealed again.
func Parse(keys string) (*Box, error) {
	b := &Box{keys: map[string]cipher.AEAD{}}
	for i, part := range strings.Split(keys, ",") {
		id, raw, ok := strings.Cut(strings.TrimSpace(part), ":")
		if !ok || !keyIDRe.MatchString(id) {
			return nil, fmt.Errorf("seal: key %d must be <id>:<key>, the id 1 to 32 letters, digits, - or _", i+1)
		}
		if b.keys[id] != nil {
			return nil, fmt.Errorf("seal: key %d repeats an id", i+1)
		}
		aead, err := newAEAD(raw)
		if err != nil {
			return nil, fmt.Errorf("seal: key %d must be %d random bytes in base64", i+1, KeyBytes)
		}
		b.keys[id] = aead
		if i == 0 {
			b.current = id
		}
	}
	return b, nil
}

func newAEAD(raw string) (cipher.AEAD, error) {
	raw = strings.TrimRight(raw, "=")
	enc := base64.RawStdEncoding
	if strings.ContainsAny(raw, "-_") {
		enc = base64.RawURLEncoding
	}
	key, err := enc.DecodeString(raw)
	if err != nil || len(key) != KeyBytes {
		return nil, errors.New("bad key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	// A fresh random 96-bit nonce for each Seal, stored in front of the
	// ciphertext: safe for 2^32 values under one key.
	return cipher.NewGCMWithRandomNonce(block)
}

// Seal returns secret sealed under the first key and tied to binding, which
// says what the value belongs to (a table and a row's owner, such as
// "mail_connections/user:42"). Open needs the same binding, so a sealed value
// copied to another row does not open there. The binding is not secret and is
// not stored in the value.
func (b *Box) Seal(secret, binding string) string {
	sealed := b.keys[b.current].Seal(nil, nil, []byte(secret), additional(b.current, binding))
	return version + "." + b.current + "." + base64.RawURLEncoding.EncodeToString(sealed)
}

// Open returns the secret Seal was given. Every failure is ErrOpen.
func (b *Box) Open(sealed, binding string) (string, error) {
	parts := strings.Split(sealed, ".")
	if len(parts) != 3 || parts[0] != version || strings.ContainsAny(sealed, "\r\n") { // the decoder skips line breaks
		return "", ErrOpen
	}
	aead := b.keys[parts[1]]
	if aead == nil {
		return "", fmt.Errorf("%w: its key is not in the list", ErrOpen)
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(parts[2])
	if err != nil {
		return "", ErrOpen
	}
	secret, err := aead.Open(nil, nil, raw, additional(parts[1], binding))
	if err != nil {
		return "", ErrOpen
	}
	return string(secret), nil
}

// additional is the authenticated data: a key id holds no NUL, so no two
// pairs give the same bytes.
func additional(keyID, binding string) []byte {
	return []byte("product-kit/seal/" + version + "\x00" + keyID + "\x00" + binding)
}
