package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
)

// KeySize is the master key length in bytes: AES-256.
const KeySize = 32

// GenerateKey returns a new random master key as standard base64, the form
// QA_VAULT_KEY_REF points at. The CLI command `forge-qa vault keygen` (I-001)
// prints it.
func GenerateKey() (string, error) {
	key := make([]byte, KeySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return "", fmt.Errorf("vault: generate key: %w", err)
	}
	return base64.StdEncoding.EncodeToString(key), nil
}

// ParseKey decodes a base64 master key and checks its length. The error never
// repeats the input.
func ParseKey(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	key, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		if key, err = base64.RawStdEncoding.DecodeString(s); err != nil {
			return nil, invalid("master key is not base64")
		}
	}
	if len(key) != KeySize {
		return nil, invalid("master key must be %d bytes, got %d", KeySize, len(key))
	}
	return key, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != KeySize {
		return nil, invalid("master key must be %d bytes, got %d", KeySize, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("vault: cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

// aad binds a sealed value to its project and name.
func aad(project, name string) []byte { return []byte(project + "|" + name) }

// seal encrypts plaintext under key with a fresh 12 byte nonce.
func seal(key []byte, project, name string, plaintext []byte) (ciphertext, nonce []byte, err error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, fmt.Errorf("vault: nonce: %w", err)
	}
	return gcm.Seal(nil, nonce, plaintext, aad(project, name)), nonce, nil
}

func open(key []byte, project, name string, ciphertext, nonce []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, ErrDecrypt
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, aad(project, name))
	if err != nil {
		return nil, ErrDecrypt
	}
	return plain, nil
}
