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

func TestWarmup(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != key {
			t.Errorf("the key goes in X-Api-Key")
		}
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/accounts":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["email"] != "tim@aenix.io" {
				t.Errorf("%v", body)
			}
			_, _ = io.WriteString(w, `{"id":4711,"email":"tim@aenix.io"}`)
		case "GET /v1/accounts/4711":
			_, _ = io.WriteString(w, `{"id":4711,"status":"warming","reputation_score":83.5}`)
		case "POST /v1/accounts/4711/suspend", "POST /v1/accounts/4711/resume":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message":"no such account for key `+key+`"}`)
		}
	}))
	defer srv.Close()
	c := New(key)
	c.BaseURL = srv.URL
	ctx := context.Background()
	id, err := c.Register(ctx, "tim@aenix.io")
	if err != nil || id != "4711" {
		t.Fatalf("%q %v", id, err)
	}
	score, state, err := c.Score(ctx, id)
	if err != nil || score != 83.5 || state != "warming" {
		t.Fatalf("%v %q %v", score, state, err)
	}
	if c.Pause(ctx, id) != nil || c.Resume(ctx, id) != nil {
		t.Fatal("pause and resume")
	}
	_, _, err = c.Score(ctx, "nope")
	if err == nil || strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "404") {
		t.Fatalf("an error names the status, never the key: %v", err)
	}
	if strings.Join(calls, ",") != "POST /v1/accounts,GET /v1/accounts/4711,POST /v1/accounts/4711/suspend,POST /v1/accounts/4711/resume,GET /v1/accounts/nope" {
		t.Fatalf("%v", calls)
	}
}
