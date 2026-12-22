package seal_test

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/more-than-code/product-kit/server/seal"
)

func key(fill byte) string {
	return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(string(rune(fill)), seal.KeyBytes)))
}

func box(t *testing.T, keys string) *seal.Box {
	t.Helper()
	b, err := seal.Parse(keys)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSealAndOpen(t *testing.T) {
	b := box(t, "k1:"+key('a'))
	for _, secret := range []string{"dd_ing_secret", "", "naïve ☂", strings.Repeat("x", 5000)} {
		s := b.Seal(secret, "row:1")
		if !strings.HasPrefix(s, "v1.k1.") || (secret != "" && strings.Contains(s, secret)) {
			t.Fatalf("sealed form %q", s)
		}
		if got, err := b.Open(s, "row:1"); err != nil || got != secret {
			t.Fatalf("Open = %q, %v; want %q", got, err, secret)
		}
	}
	if b.Seal("same", "row:1") == b.Seal("same", "row:1") {
		t.Fatal("two seals of one secret are equal: the nonce repeats")
	}
}

func TestOpenRefuses(t *testing.T) {
	b := box(t, "k1:"+key('a'))
	s := b.Seal("secret", "row:1")
	body := strings.TrimPrefix(s, "v1.k1.")
	raw, _ := base64.RawURLEncoding.DecodeString(body)
	encode := func(b []byte) string { return "v1.k1." + base64.RawURLEncoding.EncodeToString(b) }

	// Every byte is authenticated: nonce, ciphertext and tag.
	for i := range raw {
		c := append([]byte(nil), raw...)
		c[i] ^= 1
		if _, err := b.Open(encode(c), "row:1"); !errors.Is(err, seal.ErrOpen) {
			t.Fatalf("byte %d changed: %v", i, err)
		}
	}
	for name, v := range map[string]string{
		"empty": "", "no body": "v1.k1.", "short": encode(raw[:11]), "cut": encode(raw[:len(raw)-1]),
		"version": "v2.k1." + body, "unknown key": "v1.k9." + body, "extra part": s + ".x",
		"padding": s + "=", "newline": s + "\n", "plain text": "secret",
	} {
		if got, err := b.Open(v, "row:1"); !errors.Is(err, seal.ErrOpen) || got != "" {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	if _, err := b.Open(s, "row:2"); !errors.Is(err, seal.ErrOpen) {
		t.Errorf("another binding: %v", err)
	}
	// Two ids with the same bytes: the id is authenticated too.
	twin := box(t, "k1:"+key('a')+",k2:"+key('a'))
	if _, err := twin.Open("v1.k2."+body, "row:1"); !errors.Is(err, seal.ErrOpen) {
		t.Errorf("another key id: %v", err)
	}
	if _, err := box(t, "k1:"+key('b')).Open(s, "row:1"); !errors.Is(err, seal.ErrOpen) {
		t.Errorf("another key: %v", err)
	}
}

func TestKeyChange(t *testing.T) {
	old := box(t, "k1:"+key('a')).Seal("secret", "row")
	b := box(t, "k2:"+key('b')+", k1:"+key('a'))
	if got, err := b.Open(old, "row"); err != nil || got != "secret" {
		t.Fatalf("old value: %q, %v", got, err)
	}
	again := b.Seal("secret", "row")
	if !strings.HasPrefix(again, "v1.k2.") {
		t.Fatalf("sealed under %q, want the first key", again)
	}
	if got, err := box(t, "k2:"+key('b')).Open(again, "row"); err != nil || got != "secret" {
		t.Fatalf("after the old key is gone: %q, %v", got, err)
	}
}

func TestParse(t *testing.T) {
	bytes := []byte(strings.Repeat("\xfb\xef\xff", 11))[:seal.KeyBytes]
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		s := box(t, "k:"+enc.EncodeToString(bytes)).Seal("x", "")
		if _, err := box(t, "k:"+base64.StdEncoding.EncodeToString(bytes)).Open(s, ""); err != nil {
			t.Errorf("the same key in another base64 form: %v", err)
		}
	}
	for name, v := range map[string]string{
		"empty": "", "no id": key('S'), "empty id": ":" + key('S'), "bad id": "k.1:" + key('S'),
		"long id": strings.Repeat("k", 33) + ":" + key('S'), "no key": "k1:",
		"not base64":     "k1:SSSS!" + key('S'),
		"16 bytes":       "k1:" + base64.StdEncoding.EncodeToString([]byte("SSSSSSSSSSSSSSSS")),
		"33 bytes":       "k1:" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("S", 33))),
		"same id twice":  "k1:" + key('S') + ",k1:" + key('T'),
		"trailing comma": "k1:" + key('S') + ",",
	} {
		b, err := seal.Parse(v)
		if err == nil || b != nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if strings.Contains(err.Error(), "U1NT") || strings.Contains(err.Error(), "SSSS") { // U1NT is base64 of SSS
			t.Errorf("%s: the error holds the key: %v", name, err)
		}
	}
}

func TestPrintingABoxShowsNoKey(t *testing.T) {
	raw := strings.Repeat("S", seal.KeyBytes)
	b := box(t, "k1:"+base64.StdEncoding.EncodeToString([]byte(raw)))
	out := fmt.Sprintf("%v %+v %#v %+v", b, b, *b, struct{ b *seal.Box }{b})
	for _, bad := range []string{raw, "83 83 83", "0x53, 0x53", "U1NT"} {
		if strings.Contains(out, bad) {
			t.Fatalf("printed key: %s", out)
		}
	}
}
