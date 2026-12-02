package identity_test

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aenix-io/aeman-sales/internal/identity"
)

var (
	secret = []byte("shared-secret")
	now    = time.Unix(1_800_000_000, 0)
)

func verifier() *identity.Verifier {
	return &identity.Verifier{Secret: secret, Audience: "sales", Now: func() time.Time { return now }}
}

func good() identity.Claims {
	return identity.Claims{Login: "tym83", Name: "Timur", Exp: now.Unix() + 60, Aud: "sales"}
}

func TestAGoodSignatureNamesTheVisitor(t *testing.T) {
	c, err := verifier().Verify(identity.Sign(secret, good()))
	if err != nil || c.Login != "tym83" || c.Name != "Timur" {
		t.Fatalf("claims %+v, err %v", c, err)
	}
}

func TestRefusals(t *testing.T) {
	expired := good()
	expired.Exp = now.Unix() // exp must be in the future: the boundary second is already late
	otherAud := good()
	otherAud.Aud = "board"
	noLogin := good()
	noLogin.Login = " "
	valid := identity.Sign(secret, good())
	payload, _, _ := strings.Cut(valid, ".")
	forgedPayload, _, _ := strings.Cut(identity.Sign(secret, identity.Claims{Login: "mallory", Exp: now.Unix() + 60, Aud: "sales"}), ".")
	_, sig, _ := strings.Cut(valid, ".")

	cases := []struct {
		name  string
		value string
		want  error
	}{
		{"missing", "", identity.ErrMissing},
		{"signed with another key", identity.Sign([]byte("wrong-key"), good()), identity.ErrSignature},
		{"expired", identity.Sign(secret, expired), identity.ErrExpired},
		{"for another extension", identity.Sign(secret, otherAud), identity.ErrAudience},
		{"no login", identity.Sign(secret, noLogin), identity.ErrMalformed},
		{"no dot", payload, identity.ErrMalformed},
		{"signature not base64url", payload + ".***", identity.ErrMalformed},
		{"payload swapped under a valid signature", forgedPayload + "." + sig, identity.ErrSignature},
		{"payload not JSON", "bm90LWpzb24." + identity.Sign(secret, good())[len(payload)+1:], identity.ErrSignature},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := verifier().Verify(tc.value); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestNoSecretVerifiesNothing(t *testing.T) {
	v := &identity.Verifier{Audience: "sales"}
	if _, err := v.Verify(identity.Sign(nil, good())); !errors.Is(err, identity.ErrNoSecret) {
		t.Fatalf("an empty key must not verify a payload signed with an empty key: %v", err)
	}
}

func TestFromRequestReadsTheHeader(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/x/sales/state", nil)
	if _, err := verifier().FromRequest(r); !errors.Is(err, identity.ErrMissing) {
		t.Fatalf("no header: %v", err)
	}
	r.Header.Set(identity.Header, identity.Sign(secret, good()))
	if c, err := verifier().FromRequest(r); err != nil || c.Login != "tym83" {
		t.Fatalf("header: %+v %v", c, err)
	}
}
