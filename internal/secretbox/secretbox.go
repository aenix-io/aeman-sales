// Package secretbox seals the secrets the sales module keeps in its data
// repository — the mailboxes' refresh tokens — with AES-256-GCM under
// AEMAN_SALES_SECRET_KEY, so the repository never holds them in clear text.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// prefix marks the format, so a later one can be told apart.
const prefix = "v1:"

// minPassphrase is the shortest key that is not 64 hex digits.
const minPassphrase = 24

// ErrNoKey is a box without a key: AEMAN_SALES_SECRET_KEY is not set.
var ErrNoKey = errors.New("AEMAN_SALES_SECRET_KEY is not set: mailbox tokens cannot be sealed")

// ErrOpen is a sealed value that does not open with this key.
var ErrOpen = errors.New("a sealed value does not open with AEMAN_SALES_SECRET_KEY (another key, or damaged)")

// Box seals and opens secrets with one key.
type Box struct {
	aead cipher.AEAD
}

// New is a box for a key: 64 hex digits are the 32 key bytes; any other
// text of at least 24 characters is hashed into them.
func New(key string) (*Box, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, ErrNoKey
	}
	raw, err := hex.DecodeString(key)
	if err != nil || len(raw) != 32 {
		if len(key) < minPassphrase {
			return nil, errors.New("AEMAN_SALES_SECRET_KEY is too short: give 64 hex digits (openssl rand -hex 32)")
		}
		sum := sha256.Sum256([]byte(key))
		raw = sum[:]
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts a secret: "v1:" and base64 of the nonce and the sealed bytes.
func (b *Box) Seal(secret string) (string, error) {
	if b == nil {
		return "", ErrNoKey
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := b.aead.Seal(nonce, nonce, []byte(secret), nil)
	return prefix + base64.RawURLEncoding.EncodeToString(out), nil
}

// Open decrypts what Seal made. Its errors never quote the value.
func (b *Box) Open(sealed string) (string, error) {
	if b == nil {
		return "", ErrNoKey
	}
	if !strings.HasPrefix(sealed, prefix) {
		return "", ErrOpen
	}
	raw, err := base64.RawURLEncoding.DecodeString(sealed[len(prefix):])
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", ErrOpen
	}
	n := b.aead.NonceSize()
	out, err := b.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return "", ErrOpen
	}
	return string(out), nil
}
