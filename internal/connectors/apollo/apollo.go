// Package apollo is the sales module's Apollo.io enricher: the people
// search at a company (free of credits, no emails), the bulk match that
// fills emails and LinkedIn (ten people a call, a credit each) and the
// organisation enrichment. The key goes in the x-api-key header and never
// into an error.
package apollo

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aenix-io/aeman-sales/internal/connectors"
)

// DefaultBaseURL is Apollo's API.
const DefaultBaseURL = "https://api.apollo.io/api/v1"

// matchBatch is the most people bulk_match takes a call.
const matchBatch = 10

// Client is an Apollo account.
type Client struct {
	BaseURL string
	Key     string
	HTTP    *http.Client
}

// New is a client for a key.
func New(key string) *Client {
	return &Client{BaseURL: DefaultBaseURL, Key: key, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Name is the provenance it stamps.
func (c *Client) Name() string { return "apollo" }

// Cost: the search spends nothing; a matched person and an enriched
// company a credit each.
func (c *Client) Cost(op string, n int) int {
	if op == connectors.OpSearch {
		return 0
	}
	return n
}

func (c *Client) call(ctx context.Context, method, path string, q url.Values, body, out any) error {
	u := strings.TrimRight(c.BaseURL, "/") + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return connectors.Call(ctx, c.HTTP, connectors.Request{Service: "apollo", Method: method, URL: u,
		Header: http.Header{"X-Api-Key": {c.Key}, "Cache-Control": {"no-cache"}}, JSON: body, Secrets: []string{c.Key}}, out)
}

type wirePerson struct {
	ID           string `json:"id"`
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name"`
	LastNameObf  string `json:"last_name_obfuscated"`
	Name         string `json:"name"`
	Title        string `json:"title"`
	Seniority    string `json:"seniority"`
	LinkedIn     string `json:"linkedin_url"`
	Email        string `json:"email"`
	EmailStatus  string `json:"email_status"`
	HasEmail     bool   `json:"has_email"`
	City         string `json:"city"`
	Country      string `json:"country"`
	Organization struct {
		Name          string `json:"name"`
		PrimaryDomain string `json:"primary_domain"`
	} `json:"organization"`
}

func (w wirePerson) candidate() connectors.Candidate {
	name := strings.TrimSpace(w.Name)
	if name == "" {
		last := w.LastName
		if last == "" {
			last = w.LastNameObf
		}
		name = strings.TrimSpace(w.FirstName + " " + last)
	}
	email := w.Email
	if strings.Contains(email, "email_not_unlocked") {
		email = ""
	}
	loc := strings.Trim(strings.TrimSpace(w.City+", "+w.Country), ", ")
	return connectors.Candidate{ExternalID: w.ID, Name: name, Title: w.Title, Seniority: w.Seniority, LinkedIn: w.LinkedIn,
		Email: email, HasEmail: w.HasEmail || email != "", Company: w.Organization.Name, Domain: w.Organization.PrimaryDomain,
		Location: loc, Source: "apollo"}
}

// SearchPeople is /mixed_people/api_search at a company's domain.
func (c *Client) SearchPeople(ctx context.Context, q connectors.Search) ([]connectors.Candidate, error) {
	limit := q.Limit
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	body := map[string]any{"page": 1, "per_page": limit}
	if q.Domain != "" {
		body["q_organization_domains_list"] = []string{q.Domain}
	} else if q.Company != "" {
		body["q_keywords"] = q.Company
	}
	if len(q.Titles) > 0 {
		body["person_titles"] = q.Titles
	}
	if len(q.Seniorities) > 0 {
		body["person_seniorities"] = q.Seniorities
	}
	var out struct {
		People []wirePerson `json:"people"`
	}
	if err := c.call(ctx, http.MethodPost, "/mixed_people/api_search", nil, body, &out); err != nil {
		return nil, err
	}
	res := make([]connectors.Candidate, 0, len(out.People))
	for _, p := range out.People {
		res = append(res, p.candidate())
	}
	return res, nil
}

// EnrichPeople is /people/bulk_match, ten at a time.
func (c *Client) EnrichPeople(ctx context.Context, qs []connectors.PersonQuery) ([]connectors.Candidate, error) {
	var res []connectors.Candidate
	for start := 0; start < len(qs); start += matchBatch {
		end := min(start+matchBatch, len(qs))
		details := make([]map[string]string, 0, end-start)
		for _, q := range qs[start:end] {
			d := map[string]string{}
			set := func(k, v string) {
				if v = strings.TrimSpace(v); v != "" {
					d[k] = v
				}
			}
			set("id", q.ExternalID)
			set("email", q.Email)
			set("linkedin_url", q.LinkedIn)
			set("name", q.Name)
			set("domain", q.Domain)
			details = append(details, d)
		}
		var out struct {
			Matches []*wirePerson `json:"matches"`
		}
		if err := c.call(ctx, http.MethodPost, "/people/bulk_match", nil,
			map[string]any{"details": details, "reveal_personal_emails": false, "reveal_phone_number": false}, &out); err != nil {
			return res, err
		}
		// The matches come in the order asked, null where nobody matched:
		// an empty candidate keeps the order.
		for _, m := range out.Matches {
			if m == nil {
				res = append(res, connectors.Candidate{Source: "apollo"})
				continue
			}
			res = append(res, m.candidate())
		}
	}
	return res, nil
}

// EnrichCompany is /organizations/enrich by domain.
func (c *Client) EnrichCompany(ctx context.Context, domain string) (connectors.CompanyFacts, error) {
	var out struct {
		Organization struct {
			ID            string  `json:"id"`
			Name          string  `json:"name"`
			PrimaryDomain string  `json:"primary_domain"`
			LinkedIn      string  `json:"linkedin_url"`
			Industry      string  `json:"industry"`
			Country       string  `json:"country"`
			Employees     int     `json:"estimated_num_employees"`
			AnnualRevenue float64 `json:"annual_revenue"`
		} `json:"organization"`
	}
	if err := c.call(ctx, http.MethodGet, "/organizations/enrich", url.Values{"domain": {domain}}, nil, &out); err != nil {
		return connectors.CompanyFacts{}, err
	}
	o := out.Organization
	return connectors.CompanyFacts{ExternalID: o.ID, Name: o.Name, Domain: o.PrimaryDomain, LinkedIn: o.LinkedIn, Industry: o.Industry,
		Country: o.Country, Employees: o.Employees, RevenueUSD: int64(o.AnnualRevenue), Source: "apollo"}, nil
}
