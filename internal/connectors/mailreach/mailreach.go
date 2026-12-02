// Package mailreach is the sales module's warm-up connector: a mailbox is
// registered with MailReach (whose access to our Google Workspace is
// granted once in its own interface, so no mailbox password passes
// through here), paused and resumed, and its reputation score read. The
// key goes in the X-Api-Key header and never into an error.
package mailreach

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aenix-io/aemarket/internal/connectors"
)

// DefaultBaseURL is MailReach's API.
const DefaultBaseURL = "https://api.mailreach.co/api"

// Client is a MailReach account.
type Client struct {
	BaseURL string
	Key     string
	HTTP    *http.Client
	// Workspace is the MailReach email workspace (a Google service account
	// it holds) that Google Workspace mailboxes are imported into.
	Workspace string
}

// New is a client for a key.
func New(key string) *Client {
	return &Client{BaseURL: DefaultBaseURL, Key: key, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Name is the service's name.
func (c *Client) Name() string { return "mailreach" }

func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	return connectors.Call(ctx, c.HTTP, connectors.Request{Service: "mailreach", Method: method, URL: strings.TrimRight(c.BaseURL, "/") + path,
		Header: http.Header{"X-Api-Key": {"Bearer " + c.Key}}, JSON: body, Secrets: []string{c.Key}}, out)
}

// account is MailReach's account record.
type account struct {
	ID             any    `json:"id"`
	Email          string `json:"email"`
	Score          *int   `json:"score"`
	Suspended      bool   `json:"suspended"`
	WarmingEnabled bool   `json:"warming_enabled"`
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

// Register imports a Google Workspace mailbox into the email workspace and
// returns its MailReach account id.
func (c *Client) Register(ctx context.Context, email string) (string, error) {
	if c.Workspace == "" {
		return "", errors.New("mailreach: no email workspace is set (AEMARKET_MAILREACH_WORKSPACE): create one in MailReach with the Google service account and name its id")
	}
	if err := c.call(ctx, http.MethodPost, "/v1/email_workspaces/"+url.PathEscape(c.Workspace)+"/accounts",
		map[string]any{"accounts": []string{email}}, nil); err != nil {
		return "", err
	}
	var list []account
	if err := c.call(ctx, http.MethodGet, "/v1/accounts?search="+url.QueryEscape(email), nil, &list); err != nil {
		return "", err
	}
	for _, a := range list {
		if strings.EqualFold(a.Email, email) && a.id() != "" {
			return a.id(), nil
		}
	}
	return "", connectors.Errf("mailreach", "the mailbox was imported but is not listed yet; try again in a minute")
}

// Pause suspends the warm-up.
func (c *Client) Pause(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodPost, "/v1/accounts/"+url.PathEscape(id)+"/suspend", map[string]any{"suspended": true}, nil)
}

// Resume starts the warm-up again.
func (c *Client) Resume(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodPost, "/v1/accounts/"+url.PathEscape(id)+"/suspend", map[string]any{"suspended": false}, nil)
}

// Score is the account's score (0–100) and state.
func (c *Client) Score(ctx context.Context, id string) (float64, string, error) {
	var out account
	if err := c.call(ctx, http.MethodGet, "/v1/accounts/"+url.PathEscape(id), nil, &out); err != nil {
		return 0, "", err
	}
	state := "warming"
	switch {
	case out.Suspended:
		state = "suspended"
	case !out.WarmingEnabled:
		state = "idle"
	}
	if out.Score == nil {
		return 0, state, nil
	}
	return float64(*out.Score), state, nil
}
