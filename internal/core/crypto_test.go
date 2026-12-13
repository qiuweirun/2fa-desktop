package core

import (
	"bytes"
	"strings"
	"testing"
)

func TestDeriveCredentialAndVerify(t *testing.T) {
	password := "correct horse battery staple"

	verifier, kek, err := DeriveCredential(password)
	if err != nil {
		t.Fatalf("DeriveCredential: %v", err)
	}
	if !strings.HasPrefix(verifier, "$argon2id$") {
		t.Fatalf("verifier should be an argon2id string, got %q", verifier)
	}
	if len(kek) != 32 {
		t.Fatalf("kek should be 32 bytes, got %d", len(kek))
	}

	ok, err := VerifyPassword(password, verifier)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !ok {
		t.Fatal("the correct password should verify")
	}

	ok, err = VerifyPassword("wrong password", verifier)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if ok {
		t.Fatal("a wrong password must not verify")
	}
}

func TestUnlockCredentialMatchesDerive(t *testing.T) {
	password := "another good password"
	verifier, kek, err := DeriveCredential(password)
	if err != nil {
		t.Fatalf("DeriveCredential: %v", err)
	}

	ok, unlockedKEK, err := UnlockCredential(password, verifier)
	if err != nil {
		t.Fatalf("UnlockCredential: %v", err)
	}
	if !ok {
		t.Fatal("the correct password should unlock")
	}
	if !bytes.Equal(kek, unlockedKEK) {
		t.Fatal("UnlockCredential must derive the same KEK as DeriveCredential")
	}

	ok, _, err = UnlockCredential("nope", verifier)
	if err != nil {
		t.Fatalf("UnlockCredential: %v", err)
	}
	if ok {
		t.Fatal("a wrong password must not unlock")
	}
}

func TestVerifiersAreSalted(t *testing.T) {
	password := "same password"
	a, _, err := DeriveCredential(password)
	if err != nil {
		t.Fatalf("DeriveCredential: %v", err)
	}
	b, _, err := DeriveCredential(password)
	if err != nil {
		t.Fatalf("DeriveCredential: %v", err)
	}
	if a == b {
		t.Fatal("two derivations of the same password must differ, the salt is not random")
	}
}

// TestEncryptSecretUsesRandomNonce is the regression test for the classic
// GCM nonce-reuse bug: encrypting the same plaintext twice must not produce
// the same ciphertext.
func TestEncryptSecretUsesRandomNonce(t *testing.T) {
	dek := bytes.Repeat([]byte{0x11}, 32)

	first, err := EncryptSecret("JBSWY3DPEHPK3PXP", dek)
	if err != nil {
		t.Fatalf("EncryptSecret: %v", err)
	}
	second, err := EncryptSecret("JBSWY3DPEHPK3PXP", dek)
	if err != nil {
		t.Fatalf("EncryptSecret: %v", err)
	}
	if first == second {
		t.Fatal("encrypting the same plaintext twice produced identical ciphertext, the nonce is not random")
	}
}

func TestSecretRoundTrip(t *testing.T) {
	dek := bytes.Repeat([]byte{0x22}, 32)
	plain := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

	sealed, err := EncryptSecret(plain, dek)
	if err != nil {
		t.Fatalf("EncryptSecret: %v", err)
	}
	if strings.Contains(sealed, plain) {
		t.Fatal("the ciphertext must not contain the plaintext")
	}
	got, err := DecryptSecret(sealed, dek)
	if err != nil {
		t.Fatalf("DecryptSecret: %v", err)
	}
	if got != plain {
		t.Fatalf("round trip mismatch: got %q want %q", got, plain)
	}
}

func TestDecryptSecretRejectsWrongKey(t *testing.T) {
	dek := bytes.Repeat([]byte{0x33}, 32)
	other := bytes.Repeat([]byte{0x44}, 32)

	sealed, err := EncryptSecret("secret", dek)
	if err != nil {
		t.Fatalf("EncryptSecret: %v", err)
	}
	if _, err := DecryptSecret(sealed, other); err == nil {
		t.Fatal("decrypting with the wrong key must fail")
	}
}

// TestDecryptSecretRejectsTamperedCiphertext makes sure a corrupted file
// returns an error instead of panicking.
func TestDecryptSecretRejectsTamperedCiphertext(t *testing.T) {
	dek := bytes.Repeat([]byte{0x55}, 32)
	sealed, err := EncryptSecret("secret value", dek)
	if err != nil {
		t.Fatalf("EncryptSecret: %v", err)
	}

	tampered := []byte(sealed)
	tampered[len(tampered)-2] ^= 0x01
	if _, err := DecryptSecret(string(tampered), dek); err == nil {
		t.Fatal("a tampered ciphertext must not decrypt")
	}

	truncated := sealed[:len(sealed)-4]
	if _, err := DecryptSecret(truncated, dek); err == nil {
		t.Fatal("a truncated ciphertext must not decrypt")
	}
}

func TestMasterKeyWrapRoundTrip(t *testing.T) {
	dek := bytes.Repeat([]byte{0x66}, 32)
	kek := bytes.Repeat([]byte{0x77}, 32)

	wrapped, err := WrapMasterKey(dek, kek)
	if err != nil {
		t.Fatalf("WrapMasterKey: %v", err)
	}
	if strings.Contains(wrapped, string(dek)) {
		t.Fatal("the wrapped key must not contain the raw key")
	}
	got, err := UnwrapMasterKey(wrapped, kek)
	if err != nil {
		t.Fatalf("UnwrapMasterKey: %v", err)
	}
	if !bytes.Equal(got, dek) {
		t.Fatal("unwrapped key does not match")
	}
	if _, err := UnwrapMasterKey(wrapped, bytes.Repeat([]byte{0x88}, 32)); err == nil {
		t.Fatal("unwrapping with the wrong KEK must fail")
	}
}

// TestAADBindsPurpose makes sure a wrapped master key cannot be replayed as
// a session key or as an account secret.
func TestAADBindsPurpose(t *testing.T) {
	dek := bytes.Repeat([]byte{0x99}, 32)
	kek := bytes.Repeat([]byte{0xaa}, 32)

	wrapped, err := WrapMasterKey(dek, kek)
	if err != nil {
		t.Fatalf("WrapMasterKey: %v", err)
	}
	if _, err := UnwrapSessionDEK(wrapped, kek); err == nil {
		t.Fatal("a master key must not unwrap as a session key")
	}
	if _, err := DecryptSecret(wrapped, kek); err == nil {
		t.Fatal("a master key must not decrypt as a secret")
	}
}

func TestSessionKeyDerivation(t *testing.T) {
	verifier, _, err := DeriveCredential("password for session")
	if err != nil {
		t.Fatalf("DeriveCredential: %v", err)
	}
	a, err := DeriveSessionKey(verifier)
	if err != nil {
		t.Fatalf("DeriveSessionKey: %v", err)
	}
	b, err := DeriveSessionKey(verifier)
	if err != nil {
		t.Fatalf("DeriveSessionKey: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("the session key must be deterministic for a given verifier")
	}
	if len(a) != 32 {
		t.Fatalf("the session key should be 32 bytes, got %d", len(a))
	}
}

func TestConstantTimeEqual(t *testing.T) {
	if !ConstantTimeEqual("abc", "abc") {
		t.Fatal("equal strings should compare equal")
	}
	if ConstantTimeEqual("abc", "abd") {
		t.Fatal("different strings must not compare equal")
	}
	if ConstantTimeEqual("abc", "abcd") {
		t.Fatal("strings of different length must not compare equal")
	}
}

func TestParseVerifierRejectsGarbage(t *testing.T) {
	for _, bad := range []string{"", "not-a-verifier", "$argon2id$broken", "$argon2id$v=19$m=1,t=1,p=1$AAAA$AAAA"} {
		if _, err := VerifyPassword("x", bad); err == nil {
			t.Fatalf("verifier %q should be rejected", bad)
		}
	}
}
