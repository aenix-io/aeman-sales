package server

import (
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
