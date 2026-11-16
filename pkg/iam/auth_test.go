package iam

import "testing"

func TestPasswordHasherUsesArgon2AndVerifiesLegacyHash(t *testing.T) {
	hasher := NewPasswordHasher()
	hash, err := hasher.Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if len(hash) < 30 || hash[:9] != "argon2id$" {
		t.Fatalf("unexpected hash format: %q", hash)
	}
	if !hasher.Verify("correct horse battery staple", hash) {
		t.Fatal("argon2 hash rejected")
	}
	if hasher.Verify("wrong", hash) {
		t.Fatal("wrong password accepted")
	}
	legacySalt := "00112233445566778899aabbccddeeff"
	legacy := legacySalt + ":" + legacySHA256ForTest(legacySalt, "legacy-password")
	if !hasher.Verify("legacy-password", legacy) {
		t.Fatal("legacy hash rejected")
	}
}

func legacySHA256ForTest(saltHex, password string) string {
	salt, _ := hexDecodeForTest(saltHex)
	sum := sha256Sum(append(salt, []byte(password)...))
	return encodeHexForTest(sum)
}
