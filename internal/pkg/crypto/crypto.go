// Package crypto provides authenticated encryption (AES-256-GCM),
// cryptographically secure token generation, and SHA-256 hashing helpers.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

var (
	ErrInvalidKey        = errors.New("crypto: master key must be 32 bytes")
	ErrInvalidCiphertext = errors.New("crypto: invalid ciphertext")
)

// ParseMasterKey accepts a 64-char hex string or a 32-byte raw/base64 key.
func ParseMasterKey(raw string) ([]byte, error) {
	if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.RawURLEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	return nil, ErrInvalidKey
}

// IsExampleMasterKey reports whether raw matches the well-known example master key
// shipped in docker-compose.yml / documentation.
func IsExampleMasterKey(key []byte) bool {
	example, _ := hex.DecodeString("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	return len(key) == len(example) && subtle.ConstantTimeCompare(key, example) == 1
}

// DeriveSubkey derives a 32-byte purpose-bound subkey from masterKey using HKDF-SHA256.
func DeriveSubkey(masterKey []byte, purpose string) ([]byte, error) {
	if len(masterKey) != 32 {
		return nil, ErrInvalidKey
	}
	if purpose == "" {
		return nil, errors.New("crypto: purpose label is required")
	}
	return hkdf.Key(sha256.New, masterKey, nil, purpose, 32)
}

// Seal encrypts plaintext with AES-256-GCM using a random nonce and returns
// base64url(nonce || ciphertext).
func Seal(key []byte, plaintext []byte) (string, error) {
	return SealWithAAD(key, plaintext, nil)
}

// SealWithAAD encrypts plaintext with AES-256-GCM binding additional authenticated data.
func SealWithAAD(key, plaintext, aad []byte) (string, error) {
	if len(key) != 32 {
		return "", ErrInvalidKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("crypto: new cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("crypto: new gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("crypto: nonce: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, plaintext, aad)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Open decrypts a value produced by Seal.
func Open(key []byte, encoded string) ([]byte, error) {
	return OpenWithAAD(key, encoded, nil)
}

// OpenWithAAD decrypts a value produced by SealWithAAD with matching additional authenticated data.
func OpenWithAAD(key []byte, encoded string, aad []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, ErrInvalidKey
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ErrInvalidCiphertext
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("crypto: new cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("crypto: new gcm: %w", err)
	}
	if len(raw) < gcm.NonceSize() {
		return nil, ErrInvalidCiphertext
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	pt, err := gcm.Open(nil, nonce, ct, aad)
	if err != nil {
		return nil, ErrInvalidCiphertext
	}
	return pt, nil
}

// RandomToken returns a URL-safe random token with nBytes of entropy.
func RandomToken(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", fmt.Errorf("crypto: random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// SHA256Hex returns the lowercase hex SHA-256 digest of s.
func SHA256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// SHA256Base64URL returns the unpadded base64url SHA-256 digest (used for PKCE S256).
func SHA256Base64URL(s string) string {
	sum := sha256.Sum256([]byte(s))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// ConstantTimeEqual compares two strings in constant time.
func ConstantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
