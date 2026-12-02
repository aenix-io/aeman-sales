package mailreach

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const key = "mailreach-s3cr3t"

// The wire is MailReach's documented API (docs.mailreach.co/api/openapi.json):
// the key as "X-Api-Key: Bearer <key>"; a Google Workspace mailbox is imported
// into an email workspace (POST /v1/email_workspaces/{id}/accounts) and then
// found by email in GET /v1/accounts; warm-up is suspended and resumed by POST
// /v1/accounts/{id}/suspend {"suspended": true|false}; the account carries an
// integer score and a suspended flag.
func TestWarmup(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "Bearer "+key {
			t.Errorf("the key goes in X-Api-Key as Bearer <key>: %q", r.Header.Get("X-Api-Key"))
		}
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/email_workspaces/12/accounts":
			var body struct{ Accounts []string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			if len(body.Accounts) != 1 || body.Accounts[0] != "tim@aenix.io" {
				t.Errorf("%+v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"status":"done"}`)
		case "GET /v1/accounts":
			if r.URL.Query().Get("search") != "tim@aenix.io" {
				t.Errorf("search %q", r.URL.Query().Get("search"))
			}
			_, _ = io.WriteString(w, `[{"id":4700,"email":"other@aenix.io"},{"id":4711,"email":"Tim@aenix.io"}]`)
		case "GET /v1/accounts/4711":
			_, _ = io.WriteString(w, `{"id":4711,"email":"tim@aenix.io","score":83,"suspended":false,"warming_enabled":true}`)
		case "POST /v1/accounts/4711/suspend":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			calls[len(calls)-1] += map[bool]string{true: " true", false: " false"}[body["suspended"] == true]
			_, _ = io.WriteString(w, `{"id":4711}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message":"no such account for key `+key+`"}`)
		}
	}))
	defer srv.Close()
	c := New(key)
	c.BaseURL, c.Workspace = srv.URL, "12"
	ctx := context.Background()
	id, err := c.Register(ctx, "tim@aenix.io")
	if err != nil || id != "4711" {
		t.Fatalf("%q %v", id, err)
	}
	score, state, err := c.Score(ctx, id)
	if err != nil || score != 83 || state != "warming" {
		t.Fatalf("%v %q %v", score, state, err)
	}
	if c.Pause(ctx, id) != nil || c.Resume(ctx, id) != nil {
		t.Fatal("pause and resume")
	}
	_, _, err = c.Score(ctx, "nope")
	if err == nil || strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "404") {
		t.Fatalf("an error names the status, never the key: %v", err)
	}
	want := "POST /v1/email_workspaces/12/accounts,GET /v1/accounts,GET /v1/accounts/4711,POST /v1/accounts/4711/suspend true,POST /v1/accounts/4711/suspend false,GET /v1/accounts/nope"
	if strings.Join(calls, ",") != want {
		t.Fatalf("%v", calls)
	}
}

func TestRegisterNeedsAWorkspace(t *testing.T) {
	c := New(key)
	if _, err := c.Register(context.Background(), "tim@aenix.io"); err == nil || !strings.Contains(err.Error(), "AEMARKET_MAILREACH_WORKSPACE") {
		t.Fatalf("a missing workspace is said, with the variable: %v", err)
	}
}
