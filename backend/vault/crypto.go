// Package vault implements envelope encryption for secret notes: a random
// data-encryption key (DEK) per user encrypts note bodies; the DEK is stored
// wrapped by a key-encryption key (KEK) derived from the vault password.
package vault

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"

	"golang.org/x/crypto/argon2"
)

const keyLen = 32

// ErrDecrypt is returned for any authentication or decoding failure.
var ErrDecrypt = errors.New("vault: decryption failed")

// Keyring derives KEKs from credentials.
// KEK = HMAC-SHA256(pepper, Argon2id(credential, salt)).
// The pepper lives only in the server environment, so a stolen database
// alone is not enough to brute-force weak passwords offline.
type Keyring struct {
	pepper  []byte
	sem     chan struct{}
	time    uint32
	memKiB  uint32
	threads uint8
}

// NewKeyring returns a Keyring that runs at most maxConcurrent Argon2id
// derivations at once (each needs 64 MiB of RAM).
func NewKeyring(pepper []byte, maxConcurrent int) *Keyring {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	return &Keyring{
		pepper:  pepper,
		sem:     make(chan struct{}, maxConcurrent),
		time:    2,
		memKiB:  64 * 1024,
		threads: 4,
	}
}

// KEK derives the key-encryption key for one credential.
func (k *Keyring) KEK(ctx context.Context, credential string, salt []byte) ([]byte, error) {
	select {
	case k.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-k.sem }()

	stretched := argon2.IDKey([]byte(credential), salt, k.time, k.memKiB, k.threads, keyLen)
	mac := hmac.New(sha256.New, k.pepper)
	mac.Write(stretched)
	return mac.Sum(nil), nil
}

func randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := io.ReadFull(rand.Reader, b)
	return b, err
}

// NewSalt returns a random 16-byte salt.
func NewSalt() ([]byte, error) { return randomBytes(16) }

// NewDEK returns a random 32-byte data-encryption key.
func NewDEK() ([]byte, error) { return randomBytes(keyLen) }

// Seal encrypts plaintext with AES-256-GCM; output is base64(nonce||ciphertext).
func Seal(key, plaintext []byte) (string, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	nonce, err := randomBytes(gcm.NonceSize())
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, plaintext, nil)), nil
}

// Open reverses Seal.
func Open(key []byte, sealed string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return nil, ErrDecrypt
	}
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(raw) < ns {
		return nil, ErrDecrypt
	}
	pt, err := gcm.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
