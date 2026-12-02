package apollo

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aenix-io/aeman-sales/internal/connectors"
)

const key = "apollo-s3cr3t-key"

func fake(t *testing.T, h func(w http.ResponseWriter, r *http.Request, body map[string]any)) *Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != key {
			t.Errorf("%s: the key goes in x-api-key", r.URL.Path)
		}
		if strings.Contains(r.URL.RawQuery, key) {
			t.Errorf("the key never goes in the URL")
		}
		var body map[string]any
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			_ = json.Unmarshal(b, &body)
		}
		h(w, r, body)
	}))
	t.Cleanup(srv.Close)
	c := New(key)
	c.BaseURL = srv.URL
	return c
}

func TestSearchPeople(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) {
		if r.URL.Path != "/mixed_people/api_search" || r.Method != http.MethodPost {
			t.Fatalf("%s %s", r.Method, r.URL.Path)
		}
		if d := body["q_organization_domains_list"].([]any); d[0] != "acme.com" || body["person_titles"].([]any)[0] != "CTO" {
			t.Fatalf("body %v", body)
		}
		_, _ = io.WriteString(w, `{"people":[{"id":"a1","first_name":"Ann","last_name_obfuscated":"B***","title":"CTO","seniority":"c_suite","has_email":true,"organization":{"name":"Acme","primary_domain":"acme.com"}}]}`)
	})
	got, err := c.SearchPeople(context.Background(), connectors.Search{Domain: "acme.com", Titles: []string{"CTO"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "Ann B***" || got[0].ExternalID != "a1" || !got[0].HasEmail || got[0].Email != "" || got[0].Source != "apollo" {
		t.Fatalf("%+v", got)
	}
	if c.Cost(connectors.OpSearch, 25) != 0 || c.Cost(connectors.OpEnrichPerson, 3) != 3 {
		t.Fatal("the search is free, a match a credit")
	}
}

func TestBulkMatchTenAtATime(t *testing.T) {
	calls := 0
	c := fake(t, func(w http.ResponseWriter, r *http.Request, body map[string]any) {
		calls++
		details := body["details"].([]any)
		if len(details) > 10 {
			t.Fatalf("at most ten a call, got %d", len(details))
		}
		var out []map[string]any
		for _, d := range details {
			m := d.(map[string]any)
			out = append(out, map[string]any{"id": m["id"], "name": "P " + m["id"].(string), "email": m["id"].(string) + "@acme.com", "linkedin_url": "https://linkedin.com/in/" + m["id"].(string)})
		}
		out[0] = nil // nobody matched the first: its place stays
		_ = json.NewEncoder(w).Encode(map[string]any{"matches": out})
	})
	var qs []connectors.PersonQuery
	for i := range 23 {
		qs = append(qs, connectors.PersonQuery{ExternalID: string(rune('a'+i%26)) + "x"})
	}
	got, err := c.EnrichPeople(context.Background(), qs)
	if err != nil || calls != 3 || len(got) != 23 || got[0].Email != "" || got[1].Email != "bx@acme.com" {
		t.Fatalf("calls %d, got %d, err %v", calls, len(got), err)
	}
}

func TestEnrichCompany(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request, _ map[string]any) {
		if r.URL.Path != "/organizations/enrich" || r.URL.Query().Get("domain") != "acme.com" {
			t.Fatalf("%s?%s", r.URL.Path, r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, `{"organization":{"id":"o1","name":"Acme","primary_domain":"acme.com","industry":"hosting","country":"Germany","estimated_num_employees":420,"annual_revenue":52000000}}`)
	})
	f, err := c.EnrichCompany(context.Background(), "acme.com")
	if err != nil || f.Employees != 420 || f.RevenueUSD != 52000000 || f.Country != "Germany" || f.Source != "apollo" {
		t.Fatalf("%+v %v", f, err)
	}
}

func TestNoSecretInErrors(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, _ *http.Request, _ map[string]any) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"Invalid access credentials: `+key+`"}`)
	})
	_, err := c.EnrichCompany(context.Background(), "acme.com")
	if err == nil || strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "401") {
		t.Fatalf("the error says the status, never the key: %v", err)
	}
	// A transport failure quotes the URL; the key is in a header, but the
	// error is scrubbed all the same.
	c.BaseURL = "http://127.0.0.1:1/" + key
	c.HTTP = &http.Client{Timeout: time.Second}
	_, err = c.SearchPeople(context.Background(), connectors.Search{Domain: "x"})
	if err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("%v", err)
	}
}
