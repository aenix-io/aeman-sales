package server

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestOIDCVerifiedIdentity(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	var issuer string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	enc := base64.RawURLEncoding.EncodeToString
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"keys": []any{map[string]string{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "test", "n": enc(key.N.Bytes()), "e": enc(big.NewInt(int64(key.E)).Bytes())}}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	issuer = srv.URL
	s := New(Config{OIDCIssuer: issuer, OIDCClientID: "client", OIDCHostedDomain: "example.com"}, nil)
	_, provider, err := s.provider(context.Background(), "oidc")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"valid", "signature", "audience", "nonce", "unverified", "domain", "issuer", "expired"} {
		t.Run(name, func(t *testing.T) {
			claims := map[string]any{"iss": issuer, "aud": "client", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "nonce": "nonce", "sub": "subject", "email": "Alice@Example.com", "email_verified": true, "hd": "example.com"}
			signer := key
			switch name {
			case "signature":
				signer = other
			case "audience":
				claims["aud"] = "other"
			case "nonce":
				claims["nonce"] = "wrong"
			case "unverified":
				claims["email_verified"] = false
			case "domain":
				claims["hd"] = "other.com"
			case "issuer":
				claims["iss"] = "https://evil.example"
			case "expired":
				claims["exp"] = time.Now().Add(-time.Hour).Unix()
			}
			raw, _ := json.Marshal(claims)
			head := enc([]byte(`{"alg":"RS256","kid":"test"}`)) + "." + enc(raw)
			sum := sha256.Sum256([]byte(head))
			sig, _ := rsa.SignPKCS1v15(rand.Reader, signer, crypto.SHA256, sum[:])
			jwt := head + "." + enc(sig)
			token := (&oauth2.Token{AccessToken: "private"}).WithExtra(map[string]any{"id_token": jwt})
			got, err := s.identify(context.Background(), loginState{Provider: "oidc", Nonce: "nonce"}, provider, token)
			if name == "valid" {
				if err != nil || got.Principal != "oidc:alice@example.com" {
					t.Fatalf("%+v %v", got, err)
				}
			} else if err == nil {
				t.Fatal("invalid identity accepted")
			}
		})
	}
}
