// Package clay is the sales module's Clay enricher: it runs a Clay routine
// (POST /routines/{id}/run) with the inputs and polls its results
// (GET /routines/{id}/runs/{run}). Which routine finds people and which
// enriches companies is the settings' (enrichment.clay_people_routine,
// clay_company_routine); the routines' outputs are read by the field names
// below. The key goes in the clay-api-key header and never into an error.
package clay

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aenix-io/aeman-sales/internal/connectors"
)

// DefaultBaseURL is Clay's API.
const DefaultBaseURL = "https://api.clay.com/v1"

// Client is a Clay workspace.
type Client struct {
	BaseURL string
	Key     string
	HTTP    *http.Client
	// Routines returns the people and company routine ids (read from the
	// settings at call time).
	Routines func() (people, company string)
	// Poll is the wait between result polls; Timeout the longest a run is
	// waited for.
	Poll    time.Duration
	Timeout time.Duration
}

// New is a client for a key.
func New(key string, routines func() (string, string)) *Client {
	return &Client{BaseURL: DefaultBaseURL, Key: key, HTTP: &http.Client{Timeout: 30 * time.Second}, Routines: routines,
		Poll: 2 * time.Second, Timeout: 2 * time.Minute}
}

// Name is the provenance it stamps.
func (c *Client) Name() string { return "clay" }

// Cost: a row a routine processes is a credit.
func (c *Client) Cost(_ string, n int) int { return n }

func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	return connectors.Call(ctx, c.HTTP, connectors.Request{Service: "clay", Method: method, URL: strings.TrimRight(c.BaseURL, "/") + path,
		Header: http.Header{"Clay-Api-Key": {c.Key}}, JSON: body, Secrets: []string{c.Key}}, out)
}

// row is a routine's output row.
type row map[string]any

func (r row) str(keys ...string) string {
	for _, k := range keys {
		if v, ok := r[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (r row) num(keys ...string) float64 {
	for _, k := range keys {
		if v, ok := r[k].(float64); ok {
			return v
		}
	}
	return 0
}

// run starts a routine and waits for its rows.
func (c *Client) run(ctx context.Context, routine string, inputs []map[string]string) ([]row, error) {
	if routine == "" {
		return nil, errors.New("clay: no routine is set for this in the settings (enrichment.clay_people_routine, clay_company_routine)")
	}
	var started struct {
		RunID string `json:"run_id"`
	}
	id := url.PathEscape(routine)
	if err := c.call(ctx, http.MethodPost, "/routines/"+id+"/run", map[string]any{"inputs": inputs}, &started); err != nil {
		return nil, err
	}
	if started.RunID == "" {
		return nil, errors.New("clay: the routine did not start a run")
	}
	deadline := time.Now().Add(c.Timeout)
	for {
		var res struct {
			Status  string `json:"status"`
			Results []row  `json:"results"`
			Error   string `json:"error"`
		}
		if err := c.call(ctx, http.MethodGet, "/routines/"+id+"/runs/"+url.PathEscape(started.RunID), nil, &res); err != nil {
			return nil, err
		}
		switch res.Status {
		case "completed", "succeeded", "done":
			return res.Results, nil
		case "failed", "error":
			return nil, connectors.Errf("clay", "the routine run failed: %s", connectors.Redact(res.Error, c.Key))
		}
		if time.Now().After(deadline) {
			return nil, errors.New("clay: the routine run did not finish in time")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(c.Poll):
		}
	}
}

func (r row) candidate() connectors.Candidate {
	return connectors.Candidate{ExternalID: r.str("id", "clay_id"), Name: r.str("name", "full_name"), Title: r.str("title", "job_title"),
		LinkedIn: r.str("linkedin_url", "linkedin"), Email: r.str("email", "work_email"), HasEmail: r.str("email", "work_email") != "",
		Company: r.str("company", "company_name"), Domain: r.str("domain", "company_domain"), Location: r.str("location"), Source: "clay"}
}

// SearchPeople runs the people routine for a company and titles.
func (c *Client) SearchPeople(ctx context.Context, q connectors.Search) ([]connectors.Candidate, error) {
	people, _ := c.Routines()
	rows, err := c.run(ctx, people, []map[string]string{{"domain": q.Domain, "company": q.Company, "titles": strings.Join(q.Titles, ", "),
		"seniorities": strings.Join(q.Seniorities, ", ")}})
	if err != nil {
		return nil, err
	}
	out := make([]connectors.Candidate, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.candidate())
	}
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

// EnrichPeople runs the people routine with the people's details.
func (c *Client) EnrichPeople(ctx context.Context, qs []connectors.PersonQuery) ([]connectors.Candidate, error) {
	people, _ := c.Routines()
	inputs := make([]map[string]string, 0, len(qs))
	for _, q := range qs {
		inputs = append(inputs, map[string]string{"email": q.Email, "linkedin_url": q.LinkedIn, "name": q.Name, "domain": q.Domain})
	}
	rows, err := c.run(ctx, people, inputs)
	if err != nil {
		return nil, err
	}
	out := make([]connectors.Candidate, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.candidate())
	}
	return out, nil
}

// EnrichCompany runs the company routine for a domain.
func (c *Client) EnrichCompany(ctx context.Context, domain string) (connectors.CompanyFacts, error) {
	_, company := c.Routines()
	rows, err := c.run(ctx, company, []map[string]string{{"domain": domain}})
	if err != nil {
		return connectors.CompanyFacts{}, err
	}
	if len(rows) == 0 {
		return connectors.CompanyFacts{Domain: domain, Source: "clay"}, nil
	}
	r := rows[0]
	return connectors.CompanyFacts{ExternalID: r.str("id"), Name: r.str("name", "company_name"), Domain: domain, LinkedIn: r.str("linkedin_url"),
		Industry: r.str("industry"), Country: r.str("country"), Employees: int(r.num("employees", "employee_count")),
		RevenueUSD: int64(r.num("revenue_usd", "annual_revenue")), Source: "clay"}, nil
}
