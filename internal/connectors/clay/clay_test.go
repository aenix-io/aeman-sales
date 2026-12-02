package clay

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

const key = "clay-s3cr3t-key"

func fake(t *testing.T, h http.HandlerFunc) *Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Clay-Api-Key") != key {
			t.Errorf("the key goes in clay-api-key")
		}
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	c := New(key, func() (string, string) { return "rt-people", "rt-company" })
	c.BaseURL, c.Poll, c.Timeout = srv.URL, time.Millisecond, time.Second
	return c
}

// The wire is Clay's documented routines API: POST /routines/{id}/run with
// items of {id, inputs}, then GET /routines/run/{routine_run_id}/results —
// 202 while in progress, 200 with status complete, data[].result per item,
// and a cursor for the next page.
func TestRunAndPoll(t *testing.T) {
	polls := 0
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/routines/rt-people/run":
			var body struct {
				Items []struct {
					ID     string            `json:"id"`
					Inputs map[string]string `json:"inputs"`
				} `json:"items"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if len(body.Items) != 1 || body.Items[0].ID == "" || body.Items[0].Inputs["domain"] != "acme.com" || body.Items[0].Inputs["titles"] != "CTO, VP Engineering" {
				t.Fatalf("items %+v", body.Items)
			}
			_, _ = io.WriteString(w, `{"routine_run_id":"run1"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/routines/run/run1/results":
			polls++
			switch {
			case polls < 2:
				w.WriteHeader(http.StatusAccepted)
				_, _ = io.WriteString(w, `{"routine_run_id":"run1","status":"in_progress","total":1,"finished":0}`)
			case r.URL.Query().Get("cursor") == "":
				_, _ = io.WriteString(w, `{"status":"complete","cursor":"p2","data":[{"id":"row-1","status":"complete","result":{"people":[{"full_name":"Ann Berg","job_title":"CTO","work_email":"ann@acme.com","linkedin_url":"https://linkedin.com/in/ann"}]}}]}`)
			default:
				if r.URL.Query().Get("cursor") != "p2" {
					t.Fatalf("cursor %q", r.URL.Query().Get("cursor"))
				}
				_, _ = io.WriteString(w, `{"status":"complete","data":[{"id":"row-1","status":"complete","result":{"full_name":"Bo Chen","job_title":"VP Engineering"}}]}`)
			}
		default:
			t.Fatalf("%s %s", r.Method, r.URL.Path)
		}
	})
	got, err := c.SearchPeople(context.Background(), connectors.Search{Domain: "acme.com", Titles: []string{"CTO", "VP Engineering"}})
	if err != nil || len(got) != 2 || got[0].Name != "Ann Berg" || got[0].Email != "ann@acme.com" || got[0].Source != "clay" || got[1].Name != "Bo Chen" || polls != 3 {
		t.Fatalf("%+v %v polls %d — a list inside a result is flattened, every page is read", got, err, polls)
	}
}

func TestCompanyRoutine(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/run") {
			if r.URL.Path != "/routines/rt-company/run" {
				t.Fatalf("%s", r.URL.Path)
			}
			_, _ = io.WriteString(w, `{"routine_run_id":"r2"}`)
			return
		}
		_, _ = io.WriteString(w, `{"status":"complete","data":[{"id":"row-1","status":"complete","result":{"company_name":"Acme","employee_count":120,"industry":"cloud"}}]}`)
	})
	f, err := c.EnrichCompany(context.Background(), "acme.com")
	if err != nil || f.Employees != 120 || f.Name != "Acme" || f.Domain != "acme.com" {
		t.Fatalf("%+v %v", f, err)
	}
}

func TestFailuresAndSecrets(t *testing.T) {
	c := fake(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/run") {
			_, _ = io.WriteString(w, `{"routine_run_id":"r3"}`)
			return
		}
		_, _ = io.WriteString(w, `{"status":"complete","data":[{"id":"row-1","status":"failed","error":{"message":"bad key `+key+`"}}]}`)
	})
	_, err := c.EnrichCompany(context.Background(), "acme.com")
	if err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("a failed run is an error without the key: %v", err)
	}
	c2 := fake(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"message":"forbidden for `+key+`"}`)
	})
	if _, err := c2.SearchPeople(context.Background(), connectors.Search{Domain: "x"}); err == nil || strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "403") {
		t.Fatalf("%v", err)
	}
	c2.Routines = func() (string, string) { return "", "" }
	if _, err := c2.SearchPeople(context.Background(), connectors.Search{}); err == nil || !strings.Contains(err.Error(), "no routine") {
		t.Fatalf("no routine set is said: %v", err)
	}
}
