package token

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
)

func TestNewShape(t *testing.T) {
	for _, prefix := range []string{"", "dd_ing_", "skfi_"} {
		tok := New(prefix)
		if !strings.HasPrefix(tok, prefix) {
			t.Fatalf("New(%q) = %q: missing prefix", prefix, tok)
		}
		body := tok[len(prefix):]
		if len(body) != EncodedLen {
			t.Fatalf("New(%q) body length = %d, want %d", prefix, len(body), EncodedLen)
		}
		raw, err := base64.RawURLEncoding.DecodeString(body)
		if err != nil || len(raw) != Bytes {
			t.Fatalf("New(%q) body does not decode to %d bytes: %v", prefix, Bytes, err)
		}
	}
}

func TestNewIsRandom(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		tok := New("")
		if seen[tok] {
			t.Fatalf("New returned %q twice", tok)
		}
		seen[tok] = true
	}
}

func TestNewHashed(t *testing.T) {
	plain, hash := NewHashed("skfr_")
	if !strings.HasPrefix(plain, "skfr_") {
		t.Fatalf("NewHashed plain = %q: missing prefix", plain)
	}
	if !Equal(hash, Hash(plain)) {
		t.Fatal("NewHashed hash is not Hash(plain)")
	}
}

// The stored forms must match what the products store today, so adopting the
// package changes no stored value.
func TestHashMatchesProductForms(t *testing.T) {
	const plain = "dd_ing_abc"
	sum := sha256.Sum256([]byte(plain))
	if got := Hash(plain); string(got) != string(sum[:]) {
		t.Fatalf("Hash = %x, want %x", got, sum)
	}
	if got, want := HashHex(plain), hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("HashHex = %s, want %s", got, want)
	}
	// Known vector: SHA-256 of "abc".
	if got := HashHex("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("HashHex(abc) = %s", got)
	}
}

func TestEqual(t *testing.T) {
	a := Hash("one")
	cases := []struct {
		name string
		x, y []byte
		want bool
	}{
		{"same", a, Hash("one"), true},
		{"different", a, Hash("two"), false},
		{"length mismatch", a, a[:31], false},
		{"both empty", nil, []byte{}, false},
		{"one empty", a, nil, false},
	}
	for _, c := range cases {
		if got := Equal(c.x, c.y); got != c.want {
			t.Errorf("%s: Equal = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestHasPrefix(t *testing.T) {
	if !HasPrefix("dd_ing_x", "dd_ing_") {
		t.Error("HasPrefix missed a matching prefix")
	}
	if HasPrefix("dd_ing_x", "") {
		t.Error("HasPrefix matched an empty prefix")
	}
	if HasPrefix("skfi_x", "dd_ing_") {
		t.Error("HasPrefix matched another prefix")
	}
}

func TestWellFormed(t *testing.T) {
	ingest := New("skfi_")
	read := New("skfr_")
	bare := New("")
	body := ingest[len("skfi_"):]
	cases := []struct {
		name     string
		tok      string
		prefixes []string
		want     bool
	}{
		{"ingest", ingest, []string{"skfi_", "skfr_"}, true},
		{"read", read, []string{"skfi_", "skfr_"}, true},
		{"wrong prefix", ingest, []string{"skfr_"}, false},
		{"bare, no prefixes", bare, nil, true},
		{"prefixed, no prefixes", ingest, nil, false},
		{"bare, prefixes required", bare, []string{"skfi_"}, false},
		{"empty prefix in list is ignored", bare, []string{""}, false},
		{"too short", "skfi_" + body[:42], []string{"skfi_"}, false},
		{"too long", ingest + "A", []string{"skfi_"}, false},
		{"padding", "skfi_" + body[:42] + "=", []string{"skfi_"}, false},
		{"not base64url", "skfi_" + body[:42] + "+", []string{"skfi_"}, false},
		{"non-canonical last character", "skfi_" + body[:42] + nonCanonical(body[42]), []string{"skfi_"}, false},
		{"empty", "", nil, false},
	}
	for _, c := range cases {
		if got := WellFormed(c.tok, c.prefixes...); got != c.want {
			t.Errorf("%s: WellFormed(%q) = %v, want %v", c.name, c.tok, got, c.want)
		}
	}
}

// nonCanonical returns a character that differs from last only in the two
// padding bits a 43-character body carries, which strict decoding refuses.
func nonCanonical(last byte) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	i := strings.IndexByte(alphabet, last)
	return string(alphabet[i^1])
}
