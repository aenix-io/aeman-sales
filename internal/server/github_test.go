package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGitHubIdentityAndSecretRefusal(t *testing.T) {
	fail := false
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(500)
			_, _ = w.Write([]byte("private-token secret cookie"))
			return
		}
		if r.Header.Get("Authorization") != "Bearer private-token" {
			t.Error("missing token")
		}
		switch r.URL.Path {
		case "/user":
			writeJSON(w, 200, map[string]string{"login": "Alice"})
		case "/user/emails":
			writeJSON(w, 200, []any{map[string]any{"email": "Alice@Example.com", "verified": true}, map[string]any{"email": "fake@evil.com", "verified": false}})
		}
	}))
	defer provider.Close()
	s := New(Config{GitHubAPIURL: provider.URL}, nil)
	got, err := s.githubIdentity(context.Background(), persistedSession{Token: "private-token", Created: time.Now()})
	if err != nil || got.Principal != "github:alice" || len(got.Emails) != 1 || got.Emails[0] != "alice@example.com" {
		t.Fatalf("%+v %v", got, err)
	}
	fail = true
	_, err = s.githubIdentity(context.Background(), persistedSession{Token: "private-token"})
	if err == nil {
		t.Fatal("provider failure accepted")
	}
	for _, secret := range []string{"private-token", "secret", "cookie"} {
		if strings.Contains(err.Error(), secret) {
			t.Fatal("secret in error")
		}
	}
}
