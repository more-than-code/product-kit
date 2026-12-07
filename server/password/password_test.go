package password

import (
	"strings"
	"testing"
)

// Vectors made with Node 22's crypto.scryptSync(password, salt, 64), the call
// behind hashPassword in ttd-backend and bfd-backend src/lib/password.ts.
var nodeVectors = []struct{ plain, stored string }{
	{"correct horse battery", "000102030405060708090a0b0c0d0e0f:e96ec6ba8c63a23698220f37c7fc042925d430c7feadec9ceb04af03cabb9f2f1cad3fcfbd59a87b9872dc79dac9824a2cfac809032b2acd343d16464bf99488"},
	{"pässwörd-日本語-🔑-long", "ffeeddccbbaa99887766554433221100:c7cab184075e8a299e4919aadd78b102292600660e93b94e1f399c6ab7f08c3d75bfaae47b3644eae613925ed91cf182fbccd2f845b536648412e254bcc13521"},
	// Shorter than MinLength: an older password still signs in.
	{"short", "a0a1a2a3a4a5a6a7a8a9aaabacadaeaf:5fdeadc64a59e8f2e316fdd261da30acc2f406d54d8e739d34a66a538e57cb36e94a620adb07a13c8bd204df5fd0921e84e591b8d3dd1dbd40376aa253454e9b"},
}

func TestVerifyNodeHashes(t *testing.T) {
	for _, v := range nodeVectors {
		if !Verify(v.plain, v.stored) {
			t.Errorf("Verify(%q) = false for the hash Node made", v.plain)
		}
		if Verify(v.plain+"x", v.stored) {
			t.Errorf("Verify(%q+x) = true", v.plain)
		}
	}
}

func TestHashRoundTrip(t *testing.T) {
	const plain = "a new password"
	a, err := Hash(plain)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Hash(plain)
	if a == b {
		t.Fatal("two hashes of one password are equal: the salt is not random")
	}
	if len(a) != 32+1+128 || a != strings.ToLower(a) {
		t.Fatalf("stored form %q is not 32 hex, a colon and 128 hex in lower case", a)
	}
	if !Verify(plain, a) || !Verify(plain, b) {
		t.Fatal("a fresh hash does not verify")
	}
	if Verify("another password", a) {
		t.Fatal("a wrong password verifies")
	}
}

func TestHashLengthBounds(t *testing.T) {
	for _, c := range []struct {
		plain string
		ok    bool
	}{
		{strings.Repeat("a", MinLength-1), false},
		{strings.Repeat("a", MinLength), true},
		{strings.Repeat("a", MaxLength), true},
		{strings.Repeat("a", MaxLength+1), false},
		// "🔑" is two UTF-16 units, as String.length counts it.
		{strings.Repeat("🔑", MinLength/2), true},
		{strings.Repeat("🔑", MaxLength/2+1), false},
	} {
		_, err := Hash(c.plain)
		if (err == nil) != c.ok {
			t.Errorf("Hash(%d units) error = %v, want ok=%v", Len(c.plain), err, c.ok)
		}
	}
}

func TestVerifyNeverMatchesBadStored(t *testing.T) {
	good := nodeVectors[0]
	salt, key, _ := strings.Cut(good.stored, ":")
	for name, stored := range map[string]string{
		"empty":       "",
		"dummy":       DummyHash,
		"no colon":    salt + key,
		"empty salt":  ":" + key,
		"empty key":   salt + ":",
		"short key":   salt + ":" + key[:126],
		"long key":    salt + ":" + key + "00",
		"not hex":     salt + ":" + strings.Repeat("zz", 64),
		"odd salt":    salt[:31] + ":" + key,
		"three parts": good.stored + ":00",
	} {
		if Verify(good.plain, stored) {
			t.Errorf("%s: Verify = true", name)
		}
	}
	// Every zero password and salt still never matches the dummy.
	if Verify("", DummyHash) {
		t.Error("the empty password matches DummyHash")
	}
	if Verify(strings.Repeat("a", MaxLength+1), good.stored) {
		t.Error("a password over MaxLength verifies")
	}
}

func TestVerifyAcceptsUpperCaseHex(t *testing.T) {
	// Node's Buffer.from(hex) reads either case; so must a hand-migrated row.
	v := nodeVectors[0]
	if !Verify(v.plain, strings.ToUpper(v.stored)) {
		t.Error("an upper-case stored hash does not verify")
	}
}
