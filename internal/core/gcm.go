package core

import (
	"crypto/aes"
	"crypto/cipher"
	"fmt"
)

// sealWithNonce encrypts with an explicit nonce. The backup format stores
// the nonce in the clear, so it has to be passed in rather than generated.
func sealWithNonce(plaintext, key, nonce, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("core: cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("core: gcm: %w", err)
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, fmt.Errorf("core: invalid nonce size %d", len(nonce))
	}
	return gcm.Seal(nil, nonce, plaintext, aad), nil
}

// openWithNonce decrypts with an explicit nonce.
func openWithNonce(ciphertext, key, nonce, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("core: cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("core: gcm: %w", err)
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, fmt.Errorf("core: invalid nonce size %d", len(nonce))
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, fmt.Errorf("core: decrypt: %w", err)
	}
	return plain, nil
}
