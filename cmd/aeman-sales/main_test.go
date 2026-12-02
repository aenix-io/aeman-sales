package main

import (
	"errors"
	"io"
	"testing"

	"github.com/aenix-io/aeman-sales/internal/server"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestServeNeedsARepositoryAndASecret(t *testing.T) {
	if _, err := parseServe(nil, envOf(map[string]string{"AEMAN_EXTENSION_SECRET": "s"}), io.Discard); err == nil {
		t.Fatal("no data repository must not start")
	}
	if _, err := parseServe([]string{"--data-repo", "https://github.com/acme/sales"}, envOf(nil), io.Discard); err == nil {
		t.Fatal("no secret must not start: nothing aeman signs could be verified")
	}
	c, err := parseServe(nil, envOf(map[string]string{
		"AEMAN_SALES_REPO": "https://github.com/acme/sales", "AEMAN_EXTENSION_SECRET": "s",
		"AEMAN_PIPEDRIVE_TOKEN": "pd", "AEMAN_PIPEDRIVE_READONLY": "1", "AEMAN_TZ": "Europe/Prague",
	}), io.Discard)
	if err != nil || c.Listen != "127.0.0.1:8790" || c.Name != "sales" || c.PipedriveToken != "pd" || !c.PipedriveReadOnly || c.Location.String() != "Europe/Prague" {
		t.Fatalf("cfg %+v err %v", c, err)
	}
}

func TestDevLoginIsLoopbackOnly(t *testing.T) {
	env := envOf(map[string]string{"AEMAN_SALES_REPO": "/tmp/sales.git"})
	for _, listen := range []string{"127.0.0.1:8791", "localhost:8791", "[::1]:8791"} {
		if _, err := parseServe([]string{"--listen", listen, "--dev-login", "tym83"}, env, io.Discard); err != nil {
			t.Errorf("%s: %v", listen, err)
		}
	}
	for _, listen := range []string{":8791", "0.0.0.0:8791", "10.0.0.5:8791", "[::]:8791"} {
		if _, err := parseServe([]string{"--listen", listen, "--dev-login", "tym83"}, env, io.Discard); !errors.Is(err, server.ErrNotLoopback) {
			t.Errorf("%s: %v, want refused", listen, err)
		}
	}
}

func TestNameIsAnExtensionName(t *testing.T) {
	env := envOf(map[string]string{"AEMAN_SALES_REPO": "r", "AEMAN_EXTENSION_SECRET": "s"})
	for _, bad := range []string{"Sales", "1sales", "sa_les"} {
		if _, err := parseServe([]string{"--name", bad}, env, io.Discard); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestPipedriveReadOnlyFlag(t *testing.T) {
	for v, want := range map[string]bool{"": false, "0": false, "false": false, "no": false, "1": true, "true": true, "yes": true} {
		if got := yes(v); got != want {
			t.Errorf("yes(%q) = %v", v, got)
		}
	}
}
