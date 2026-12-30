// Package seal protects stored values: keyed fingerprints for looking them up,
// encryption for reading them back, and random tokens. Every format here is
// already in the database, so none may change.
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
)

// Fingerprint is a keyed hash. The label keeps one use of a key apart from
// another.
func Fingerprint(key []byte, label, value string) []byte {
	hash := hmac.New(sha256.New, key)
	hash.Write([]byte(label))
	hash.Write([]byte{0})
	hash.Write([]byte(value))
	return hash.Sum(nil)
}

// Equal compares two fingerprints without revealing where they differ.
func Equal(a, b []byte) bool { return hmac.Equal(a, b) }

// Every encrypted value starts with these two.
const (
	NonceSize = 12
	TagSize   = 16
)

// Encrypt returns the nonce, the authentication tag, and then the ciphertext,
// using AES-256-GCM. Decrypting needs the same label.
func Encrypt[T string | []byte](key []byte, label string, value T) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, NonceSize)
	rand.Read(nonce)
	sealed := aead.Seal(nil, nonce, []byte(value), []byte(label))
	split := len(sealed) - TagSize // Go puts the tag last.
	packed := append(nonce, sealed[split:]...)
	return append(packed, sealed[:split]...), nil
}

func Decrypt(key []byte, label string, packed []byte) (string, error) {
	value, err := DecryptBytes(key, label, packed)
	return string(value), err
}

// DecryptBytes is for a key inside, which the caller can clear after use.
func DecryptBytes(key []byte, label string, packed []byte) ([]byte, error) {
	if len(packed) <= NonceSize+TagSize {
		return nil, errors.New("encrypted value is too short")
	}
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	nonce, rest := packed[:NonceSize], packed[NonceSize:]
	sealed := append(append([]byte{}, rest[TagSize:]...), rest[:TagSize]...)
	return aead.Open(nil, nonce, sealed, []byte(label))
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Token returns 256 random bits as 43 characters that are safe in a URL.
func Token() string {
	value := make([]byte, 32)
	rand.Read(value)
	return base64.RawURLEncoding.EncodeToString(value)
}

// Code returns six random digits, for someone to type.
func Code() string {
	number, _ := rand.Int(rand.Reader, big.NewInt(1_000_000)) // It never fails.
	return fmt.Sprintf("%06d", number)
}
