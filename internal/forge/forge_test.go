package forge_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aenix-io/aeman-sales/internal/forge"
)

// fakeForge answers the one question per token: the body (or status) it is
// given for that bearer.
func fakeForge(t *testing.T, wantPath string, answers map[string]string, statuses map[string]int) *forge.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != wantPath {
			t.Errorf("asked %s, want %s", r.URL.EscapedPath(), wantPath)
		}
		tok := r.Header.Get("Authorization")[len("Bearer "):]
		if code, ok := statuses[tok]; ok {
			w.WriteHeader(code)
			return
		}
		_, _ = w.Write([]byte(answers[tok]))
	}))
	t.Cleanup(srv.Close)
	return &forge.Client{HTTP: srv.Client(), APIBase: func(forge.Kind, string) string { return srv.URL }}
}

func TestGitHubPermissions(t *testing.T) {
	c := fakeForge(t, "/repos/aenix-org/sales-data", map[string]string{
		"reader": `{"permissions":{"pull":true}}`,
		"triage": `{"permissions":{"triage":true}}`,
		"writer": `{"permissions":{"pull":true,"push":true}}`,
		"admin":  `{"permissions":{"admin":true}}`,
	}, map[string]int{"stranger": http.StatusNotFound, "revoked": http.StatusUnauthorized, "limited": http.StatusTooManyRequests})
	for tok, want := range map[string][2]bool{
		"reader": {true, false}, "triage": {true, false}, "writer": {true, true}, "admin": {true, true}, "stranger": {false, false},
	} {
		r, w, err := c.Access(context.Background(), forge.GitHub, tok, "https://github.com/aenix-org/sales-data.git")
		if err != nil || r != want[0] || w != want[1] {
			t.Errorf("%s: read %v write %v err %v, want %v", tok, r, w, err, want)
		}
	}
	if _, _, err := c.Access(context.Background(), forge.GitHub, "revoked", "https://github.com/aenix-org/sales-data"); !errors.Is(err, forge.ErrBadToken) {
		t.Errorf("a refused token is an error, not no-access: %v", err)
	}
	if _, _, err := c.Access(context.Background(), forge.GitHub, "limited", "https://github.com/aenix-org/sales-data"); err == nil {
		t.Error("rate limiting is an error, not no-access")
	}
}

func TestGitLabAccessLevels(t *testing.T) {
	c := fakeForge(t, "/projects/aenix%2Fteam%2Fsales-data", map[string]string{
		"guest":     `{"visibility":"private","permissions":{"project_access":{"access_level":10}}}`,
		"reporter":  `{"visibility":"private","permissions":{"project_access":{"access_level":20}}}`,
		"developer": `{"visibility":"private","permissions":{"group_access":{"access_level":30},"project_access":{"access_level":20}}}`,
		"internal":  `{"visibility":"internal","permissions":{}}`,
	}, nil)
	for tok, want := range map[string][2]bool{
		"guest": {false, false}, "reporter": {true, false}, "developer": {true, true}, "internal": {true, false},
	} {
		r, w, err := c.Access(context.Background(), forge.GitLab, tok, "https://gitlab.example.com/aenix/team/sales-data.git")
		if err != nil || r != want[0] || w != want[1] {
			t.Errorf("%s: read %v write %v err %v, want %v", tok, r, w, err, want)
		}
	}
}

func TestDefaultAPIBase(t *testing.T) {
	for _, tc := range []struct {
		kind forge.Kind
		host string
		want string
	}{
		{forge.GitHub, "github.com", "https://api.github.com"},
		{forge.GitHub, "ghe.example.com", "https://ghe.example.com/api/v3"},
		{forge.GitLab, "gitlab.com", "https://gitlab.com/api/v4"},
	} {
		if got := forge.DefaultAPIBase(tc.kind, tc.host); got != tc.want {
			t.Errorf("%s %s = %s", tc.kind, tc.host, got)
		}
	}
	if forge.Host("/tmp/sales.git") != "" || forge.Host("https://GitHub.com/a/b") != "github.com" {
		t.Error("Host")
	}
}
