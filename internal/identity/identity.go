// Package identity verifies the visitor aeman vouches for on every request
// it forwards to an extension (design/extensions.md, "Identity"): the
// X-Aeman-Identity header is base64url(JSON payload) "." base64url(HMAC-SHA256
// of that payload with the shared AEMAN_EXTENSION_SECRET). The payload names
// the login, the audience (the extension's name) and an expiry a minute out.
package identity

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Header is the request header aeman signs the visitor into.
const Header = "X-Aeman-Identity"

// The refusals; each answers 401.
var (
	ErrMissing   = errors.New("no identity: sign in through aeman")
	ErrMalformed = errors.New("the identity is malformed")
	ErrSignature = errors.New("the identity's signature does not verify")
	ErrExpired   = errors.New("the identity has expired")
	ErrAudience  = errors.New("the identity is for another extension")
	ErrNoSecret  = errors.New("no extension secret is configured")
)

// Claims is the signed payload.
type Claims struct {
	Login string `json:"login"`
	Name  string `json:"name,omitempty"`
	Exp   int64  `json:"exp"`
	Aud   string `json:"aud"`
}

var enc = base64.RawURLEncoding

func mac(secret []byte, payload string) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(payload))
	return m.Sum(nil)
}

// Sign builds the header value aeman would send for c — for tests and for
// tools that stand in for aeman.
func Sign(secret []byte, c Claims) string {
	raw, _ := json.Marshal(c)
	payload := enc.EncodeToString(raw)
	return payload + "." + enc.EncodeToString(mac(secret, payload))
}

// Verifier checks the header against the shared secret and this
// extension's name.
type Verifier struct {
	Secret []byte
	// Audience is the extension's name, the aud the payload must carry.
	Audience string
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// Verify checks a header value: the signature first (constant-time), then
// the audience and the expiry, and a login must be named.
func (v *Verifier) Verify(value string) (Claims, error) {
	var c Claims
	if len(v.Secret) == 0 {
		return c, ErrNoSecret
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return c, ErrMissing
	}
	payload, sig, ok := strings.Cut(value, ".")
	if !ok || payload == "" || sig == "" {
		return c, ErrMalformed
	}
	got, err := enc.DecodeString(sig)
	if err != nil {
		return c, ErrMalformed
	}
	if !hmac.Equal(got, mac(v.Secret, payload)) {
		return c, ErrSignature
	}
	raw, err := enc.DecodeString(payload)
	if err != nil {
		return c, ErrMalformed
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return Claims{}, ErrMalformed
	}
	if c.Aud != v.Audience {
		return Claims{}, ErrAudience
	}
	now := time.Now
	if v.Now != nil {
		now = v.Now
	}
	if c.Exp <= now().Unix() {
		return Claims{}, ErrExpired
	}
	if strings.TrimSpace(c.Login) == "" {
		return Claims{}, ErrMalformed
	}
	return c, nil
}

// FromRequest verifies the request's identity header.
func (v *Verifier) FromRequest(r *http.Request) (Claims, error) {
	return v.Verify(r.Header.Get(Header))
}
