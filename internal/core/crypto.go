// Package core implements the security-critical logic of 2fa-desktop.
//
// It has no dependency on any UI framework, so every rule about passwords,
// key derivation and secret handling lives in one testable place.
//
// # Key hierarchy
//
//	master password ──Argon2id(64B)──> master
//	                                    ├─ [0:32] verifier   stored in the db
//	                                    └─ [32:64] seed ──HKDF──> KEK
//
//	KEK  ──AES-256-GCM──> wrapped DEK      stored in the db
//	DEK  ──AES-256-GCM──> every secret      the actual data protection
//
// The verifier and the key-encryption key are deliberately separate. The
// verifier is stored in clear text, but Argon2id output is a PRF and only one
// half of it is persisted, so a leaked database file cannot be turned into
// the key that decrypts the secrets.
package core

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime/debug"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters. They follow the OWASP recommendation for password
// hashing and are deliberately expensive to attack in parallel.
const (
	argonTime    uint32 = 3
	argonMemory  uint32 = 64 * 1024
	argonThreads uint8  = 4

	// argonKeyLen is the total Argon2id output: 32 bytes of verifier
	// followed by 32 bytes of key-encryption seed.
	argonKeyLen uint32 = 64
	verifierLen        = argonKeyLen / 2
)

// releaseKDFMemory gives the memory of the key derivation back to the
// operating system.
//
// Argon2id needs 64 MiB of memory to be expensive to attack, and the Go
// runtime holds on to that memory for later use instead of returning it.
// The process would then sit on 64 MiB more than it needs for the rest of
// its life, for the sake of one moment. Releasing it costs a collection
// and a few milliseconds, and it happens when the vault is opened.
func releaseKDFMemory() {
	debug.FreeOSMemory()
}

const (
	// labelKEK derives the key-encryption key from the Argon2id seed.
	labelKEK = "2fa-desktop/kek/v1"
	// labelSession derives the session key from the stored verifier.
	labelSession = "2fa-desktop/session/v1"

	// aadMaster binds a wrapped DEK to its purpose.
	aadMaster = "2fa-desktop/master-key/v1"
	// aadSecret binds an account secret to its purpose.
	aadSecret = "2fa-desktop/secret/v1"
	// aadSessionDEK binds a session-wrapped DEK to its purpose.
	aadSessionDEK = "2fa-desktop/session-dek/v1"

	// sealedPrefix marks a value written in the current format.
	sealedPrefix = "v2:"
)

// ErrInvalidPassword is returned when a password does not match the verifier.
var ErrInvalidPassword = errors.New("core: invalid password")

// b64 is the encoding used for everything this package writes.
var b64 = base64.RawStdEncoding

// RandomBytes returns n cryptographically secure random bytes.
func RandomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("core: random bytes: %w", err)
	}
	return b, nil
}

// ---------------------------------------------------------------------------
// Password derivation
// ---------------------------------------------------------------------------

// DeriveCredential derives a new verifier and the matching KEK from a
// password, running Argon2id exactly once.
//
// The returned verifier is safe to store. The KEK must never be persisted.
func DeriveCredential(password string) (verifier string, kek []byte, err error) {
	salt, err := RandomBytes(16)
	if err != nil {
		return "", nil, err
	}
	master := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	releaseKDFMemory()
	verifier = encodeVerifier(salt, master[:verifierLen])
	kek, err = hkdf.Key(sha256.New, master[verifierLen:], nil, labelKEK, 32)
	if err != nil {
		return "", nil, fmt.Errorf("core: derive kek: %w", err)
	}
	return verifier, kek, nil
}

// VerifyPassword reports whether the password matches the stored verifier.
// The comparison is constant time.
func VerifyPassword(password, verifier string) (bool, error) {
	salt, stored, err := parseVerifier(verifier)
	if err != nil {
		return false, err
	}
	master := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	releaseKDFMemory()
	return hmac.Equal(master[:verifierLen], stored), nil
}

// UnlockCredential verifies a password and returns the matching KEK. It runs
// Argon2id once, so it is cheaper than VerifyPassword followed by a separate
// KEK derivation.
func UnlockCredential(password, verifier string) (bool, []byte, error) {
	salt, stored, err := parseVerifier(verifier)
	if err != nil {
		return false, nil, err
	}
	master := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	releaseKDFMemory()
	if !hmac.Equal(master[:verifierLen], stored) {
		return false, nil, nil
	}
	kek, err := hkdf.Key(sha256.New, master[verifierLen:], nil, labelKEK, 32)
	if err != nil {
		return false, nil, fmt.Errorf("core: derive kek: %w", err)
	}
	return true, kek, nil
}

// encodeVerifier renders a verifier as a PHC-like string:
//
//	$argon2id$v=19$m=65536,t=3,p=4$<salt>$<verifier>
func encodeVerifier(salt, verifier []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(verifier))
}

func parseVerifier(encoded string) (salt, verifier []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return nil, nil, errors.New("core: malformed verifier")
	}
	if salt, err = b64.DecodeString(parts[4]); err != nil {
		return nil, nil, fmt.Errorf("core: malformed verifier salt: %w", err)
	}
	if verifier, err = b64.DecodeString(parts[5]); err != nil {
		return nil, nil, fmt.Errorf("core: malformed verifier: %w", err)
	}
	if len(verifier) != int(verifierLen) {
		return nil, nil, fmt.Errorf("core: unexpected verifier length %d", len(verifier))
	}
	return salt, verifier, nil
}

// DeriveSessionKey derives the session key from a stored verifier. It needs
// no password, which is what makes an unlocked session possible.
func DeriveSessionKey(verifier string) ([]byte, error) {
	_, stored, err := parseVerifier(verifier)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, stored, nil, labelSession, 32)
	if err != nil {
		return nil, fmt.Errorf("core: derive session key: %w", err)
	}
	return key, nil
}

// ---------------------------------------------------------------------------
// AES-256-GCM
// ---------------------------------------------------------------------------

// EncryptSecret encrypts an account secret under the DEK.
//
// Every call uses a fresh random nonce. Reusing a nonce under GCM is
// catastrophic: it leaks the authentication key and allows forgery.
func EncryptSecret(plaintext string, dek []byte) (string, error) {
	sealed, err := sealGCM([]byte(plaintext), dek, aadSecret)
	if err != nil {
		return "", err
	}
	return sealedPrefix + b64.EncodeToString(sealed), nil
}

// DecryptSecret decrypts an account secret written in the current format.
func DecryptSecret(stored string, dek []byte) (string, error) {
	raw, err := b64.DecodeString(strings.TrimPrefix(stored, sealedPrefix))
	if err != nil {
		return "", fmt.Errorf("core: malformed secret: %w", err)
	}
	plain, err := openGCM(raw, dek, aadSecret)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// WrapMasterKey encrypts the DEK under the KEK so it can be stored in the
// database.
func WrapMasterKey(dek, kek []byte) (string, error) {
	sealed, err := sealGCM(dek, kek, aadMaster)
	if err != nil {
		return "", err
	}
	return sealedPrefix + b64.EncodeToString(sealed), nil
}

// UnwrapMasterKey recovers the DEK from its stored form.
func UnwrapMasterKey(stored string, kek []byte) ([]byte, error) {
	raw, err := b64.DecodeString(strings.TrimPrefix(stored, sealedPrefix))
	if err != nil {
		return nil, fmt.Errorf("core: malformed master key: %w", err)
	}
	return openGCM(raw, kek, aadMaster)
}

// WrapSessionDEK encrypts the DEK under the session key, so an unlocked
// session survives a restart without asking for the password again.
func WrapSessionDEK(dek, sessionKey []byte) (string, error) {
	sealed, err := sealGCM(dek, sessionKey, aadSessionDEK)
	if err != nil {
		return "", err
	}
	return sealedPrefix + b64.EncodeToString(sealed), nil
}

// UnwrapSessionDEK recovers the DEK from its session-wrapped form.
func UnwrapSessionDEK(stored string, sessionKey []byte) ([]byte, error) {
	raw, err := b64.DecodeString(strings.TrimPrefix(stored, sealedPrefix))
	if err != nil {
		return nil, fmt.Errorf("core: malformed session key: %w", err)
	}
	return openGCM(raw, sessionKey, aadSessionDEK)
}

func sealGCM(plaintext, key []byte, aad string) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("core: cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("core: gcm: %w", err)
	}
	nonce, err := RandomBytes(gcm.NonceSize())
	if err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, []byte(aad)), nil
}

func openGCM(data, key []byte, aad string) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("core: cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("core: gcm: %w", err)
	}
	if len(data) < gcm.NonceSize() {
		return nil, errors.New("core: ciphertext too short")
	}
	nonce, ciphertext := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte(aad))
	if err != nil {
		return nil, fmt.Errorf("core: decrypt: %w", err)
	}
	return plain, nil
}

// ConstantTimeEqual compares two strings without leaking their content
// through timing.
func ConstantTimeEqual(a, b string) bool {
	return hmac.Equal([]byte(a), []byte(b))
}

// RandomHex returns n random bytes rendered as hex. It is used for opaque
// identifiers that must not be guessable.
func RandomHex(n int) (string, error) {
	b, err := RandomBytes(n)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
