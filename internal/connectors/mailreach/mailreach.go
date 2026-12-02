// Package mailreach is the sales module's warm-up connector: a mailbox is
// registered with MailReach (whose access to our Google Workspace is
// granted once in its own interface, so no mailbox password passes
// through here), paused and resumed, and its reputation score read. The
// key goes in the X-Api-Key header and never into an error.
package mailreach

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aenix-io/aeman-sales/internal/connectors"
)

// DefaultBaseURL is MailReach's API.
const DefaultBaseURL = "https://api.mailreach.co/api"

// Client is a MailReach account.
type Client struct {
	BaseURL string
	Key     string
	HTTP    *http.Client
}

// New is a client for a key.
func New(key string) *Client {
	return &Client{BaseURL: DefaultBaseURL, Key: key, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Name is the service's name.
func (c *Client) Name() string { return "mailreach" }

func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	return connectors.Call(ctx, c.HTTP, connectors.Request{Service: "mailreach", Method: method, URL: strings.TrimRight(c.BaseURL, "/") + path,
		Header: http.Header{"X-Api-Key": {c.Key}}, JSON: body, Secrets: []string{c.Key}}, out)
}

// account is MailReach's account record; the id comes as a number or a
// string, the score under one of two names.
type account struct {
	ID         any      `json:"id"`
	Email      string   `json:"email"`
	Status     string   `json:"status"`
	Score      *float64 `json:"score"`
	Reputation *float64 `json:"reputation_score"`
	Suspended  bool     `json:"suspended"`
}

func (a account) id() string {
	switch v := a.ID.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatInt(int64(v), 10)
	}
	return ""
}

// Register adds the mailbox to warm-up as a Google Workspace account.
func (c *Client) Register(ctx context.Context, email string) (string, error) {
	var out account
	if err := c.call(ctx, http.MethodPost, "/v1/accounts", map[string]any{"email": email, "provider": "google_workspace"}, &out); err != nil {
		return "", err
	}
	if out.id() == "" {
		return "", connectors.Errf("mailreach", "the answer named no account")
	}
	return out.id(), nil
}

// Pause suspends the warm-up.
func (c *Client) Pause(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodPost, "/v1/accounts/"+url.PathEscape(id)+"/suspend", nil, nil)
}

// Resume starts the warm-up again.
func (c *Client) Resume(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodPost, "/v1/accounts/"+url.PathEscape(id)+"/resume", nil, nil)
}

// Score is the account's reputation (0–100) and state.
func (c *Client) Score(ctx context.Context, id string) (float64, string, error) {
	var out account
	if err := c.call(ctx, http.MethodGet, "/v1/accounts/"+url.PathEscape(id), nil, &out); err != nil {
		return 0, "", err
	}
	score := out.Score
	if score == nil {
		score = out.Reputation
	}
	state := out.Status
	if out.Suspended {
		state = "suspended"
	}
	if score == nil {
		return 0, state, nil
	}
	return *score, state, nil
}
