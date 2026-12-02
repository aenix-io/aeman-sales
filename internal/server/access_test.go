package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aenix-io/aemarket/internal/access"
	"github.com/aenix-io/aemarket/internal/salestest"
)

func TestRESTAccessAndRevocation(t *testing.T) {
	f := salestest.New(t)
	p := access.Policy{Users: map[string]access.User{"reader": {GitHub: "reader"}, "editor": {GitHub: "editor"}}, Bindings: []access.Binding{{Role: "viewer", Users: []string{"reader"}}, {Role: "editor", Users: []string{"editor"}}}}
	if err := f.Store.SetPolicy("root", p); err != nil {
		t.Fatal(err)
	}
	s := New(Config{PublicURL: "https://market.test", Admins: []string{"github:root"}}, f.Svc)
	ids := map[string]string{}
	for _, login := range []string{"reader", "editor", "root"} {
		ids[login] = s.auth.putSession(persistedSession{Principal: "github:" + login, Created: time.Now()})
	}
	for _, tc := range []struct {
		user, method, path string
		want               int
	}{
		{"", "GET", "/api/state", 401}, {"reader", "GET", "/api/state", 200}, {"reader", "POST", "/api/companies", 403},
		{"editor", "GET", "/api/access/policy", 403}, {"editor", "GET", "/api/connectors", 403}, {"editor", "PATCH", "/api/settings", 403},
		{"root", "GET", "/api/access/review", 200}, {"root", "GET", "/api/access/policy", 200},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{}`))
		r.Header.Set("Origin", "https://market.test")
		if tc.user != "" {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: ids[tc.user]})
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%+v: %d %s", tc, w.Code, w.Body.String())
		}
	}
	p.Bindings = nil
	if err := f.Store.SetPolicy("root", p); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/api/state", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: ids["reader"]})
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("revocation: %d", w.Code)
	}
}

func TestPolicyProblemsAndUnifiedAuthors(t *testing.T) {
	f := salestest.New(t)
	policy := access.Policy{Users: map[string]access.User{"person": {GitHub: "alice", Emails: []string{"alice@example.com"}}}, Admins: []string{"person"}}
	if err := f.Store.SetPolicy("person", policy); err != nil {
		t.Fatal(err)
	}
	s := New(Config{PublicURL: "https://market.test"}, f.Svc)
	github := s.auth.putSession(persistedSession{Principal: "github:alice", Created: time.Now()})
	oidc := s.auth.putSession(persistedSession{Principal: "oidc:alice@example.com", Emails: []string{"alice@example.com"}, Created: time.Now()})
	call := func(method, path, id, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Origin", "https://market.test")
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: id})
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	for _, body := range []string{
		`{"users":{"person":{"github":"alice"}},"admins":[]}`,
		`{"users":{"person":{"github":"alice"}},"admins":["person"],"bindings":[{"role":"unknown","users":["person"]}]}`,
		`{"users":{"person":{"github":"alice"},"other":{"github":"ALICE"}},"admins":["person"]}`,
	} {
		w := call("PUT", "/api/access/policy", github, body)
		if w.Code != 422 || w.Header().Get("Content-Type") != "application/problem+json" {
			t.Fatalf("policy validation: %d %s", w.Code, w.Body.String())
		}
	}
	w := call("POST", "/api/companies", github, `{"name":"Acme"}`)
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	var company map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &company)
	for _, id := range []string{github, oidc} {
		raw, _ := json.Marshal(map[string]any{"kind": "like", "company_id": company["id"]})
		w = call("POST", "/api/touches", id, string(raw))
		if w.Code != 201 {
			t.Fatal(w.Body.String())
		}
		var touch map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &touch)
		if touch["by"] != "person" {
			t.Fatal("provider identity escaped into author history")
		}
	}
}
