package api_test

import (
	"net/http"
	"testing"

	"github.com/aenix-io/aemarket/internal/salestest"
	"github.com/aenix-io/aemarket/internal/service"
)

func TestHTTPv4Routes(t *testing.T) {
	f := salestest.New(t)
	srv := serve(t, f, service.Visitor{Login: "tim", CanRead: true, CanWrite: true})
	_, co := call(t, srv, "POST", "/api/companies", map[string]any{"name": "Acme"})
	_, p := call(t, srv, "POST", "/api/people", map[string]any{"name": "Anna", "company_id": co["id"]})

	code, tender := call(t, srv, "POST", "/api/signals", map[string]any{"category": "tender", "title": "Cloud", "buyer": "City of Bern", "platform": "simap.ch", "deadline": "2026-12-20"})
	if code != http.StatusCreated || tender["buyer"] != "City of Bern" {
		t.Fatalf("tender: %d %v", code, tender)
	}
	code, out := call(t, srv, "POST", "/api/signals/"+tender["id"].(string)+"/buyer", nil)
	if code != http.StatusOK || out["created"] != true || out["company"].(map[string]any)["country"] != "Switzerland" {
		t.Fatalf("buyer: %d %v", code, out)
	}

	_, sig := call(t, srv, "POST", "/api/signals", map[string]any{"company_id": co["id"], "category": "post", "title": "A post", "person_name": "A. Nonym"})
	code, linked := call(t, srv, "POST", "/api/signals/"+sig["id"].(string)+"/person", map[string]any{"person_id": p["id"]})
	if code != http.StatusOK || linked["person_id"] != p["id"] {
		t.Fatalf("link: %d %v", code, linked)
	}

	code, ev := call(t, srv, "POST", "/api/events", map[string]any{"name": "Fair", "date": "2027-02-01", "kind": "exhibition", "role": "exhibiting", "region": "me"})
	if code != http.StatusCreated {
		t.Fatalf("event: %d %v", code, ev)
	}
	code, ev = call(t, srv, "PATCH", "/api/events/"+ev["id"].(string), map[string]any{"cost": "USD 5k"})
	if code != http.StatusOK || ev["role"] != "exhibiting" || ev["cost"] != "USD 5k" {
		t.Fatalf("patch: %d %v", code, ev)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/api/events?region=me", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("list: %v %v", err, resp)
	}
	_ = resp.Body.Close()

	code, links := call(t, srv, "POST", "/api/integrator-links", map[string]any{"links": []map[string]any{{"company_id": co["id"], "name": "Someone", "what": "Racks"}}})
	if code != http.StatusOK || len(links["added"].([]any)) != 1 {
		t.Fatalf("links: %d %v", code, links)
	}
	code, fb := call(t, srv, "POST", "/api/feedback", map[string]any{"element": "page > main", "route": "/", "quote": "this word", "text": "Rename"})
	if code != http.StatusCreated || fb["quote"] != "this word" {
		t.Fatalf("feedback: %d %v", code, fb)
	}
}
