// Package forge asks a forge, as the visitor, what their token may do with
// the sales data repository: on GitHub GET /repos/{owner}/{repo} and its
// permissions block, on GitLab GET /projects/{path} and its access level.
// It is the one question aeman's own forge layer answers for the board's
// repositories, copied here because that layer is internal to aeman.
package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Kind is the forge's flavour.
type Kind string

// The forges aeman signs in with.
const (
	GitHub Kind = "github"
	GitLab Kind = "gitlab"
)

// GitLab's access levels.
const (
	gitlabReporter  = 20 // reads the repository
	gitlabDeveloper = 30 // pushes to it
)

// ErrBadToken is a token the forge does not accept.
var ErrBadToken = errors.New("the forge does not accept this token")

// Client asks the forge.
type Client struct {
	HTTP *http.Client
	// APIBase overrides where the API of a forge host lives; nil is the
	// public default (api.github.com for github.com, /api/v3 on a GitHub
	// Enterprise host, /api/v4 on GitLab).
	APIBase func(kind Kind, host string) string
}

// DefaultAPIBase is where a forge host's REST API lives.
func DefaultAPIBase(kind Kind, host string) string {
	if kind == GitLab {
		return "https://" + host + "/api/v4"
	}
	if host == "github.com" {
		return "https://api.github.com"
	}
	return "https://" + host + "/api/v3"
}

// Host is a repository URL's host, lower-cased; "" for a path or an
// scp-like address without one.
func Host(repoURL string) string {
	u, err := url.Parse(repoURL)
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Host)
}

// RepoPath is a repository URL's path segments without the host and the
// .git suffix: owner/repo on GitHub, group/…/project on GitLab.
func RepoPath(repoURL string) []string {
	s := strings.TrimSuffix(strings.TrimSuffix(strings.TrimRight(repoURL, "/"), ".git"), "/")
	hosted := false
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
		hosted = true
	}
	if i := strings.Index(s, ":"); i >= 0 && !strings.Contains(s[:i], "/") {
		s = s[i+1:]
		hosted = false
	}
	parts := strings.Split(strings.Trim(s, "/"), "/")
	if hosted && len(parts) > 0 {
		parts = parts[1:]
	}
	out := parts[:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Access is what token may do with the repository at repoURL on a forge of
// the given kind. A repository the token cannot see is no access, not an
// error; a token the forge refuses is ErrBadToken.
func (c *Client) Access(ctx context.Context, kind Kind, token, repoURL string) (read, write bool, err error) {
	host := Host(repoURL)
	if host == "" {
		return false, false, fmt.Errorf("repository url %q has no host to ask", repoURL)
	}
	base := DefaultAPIBase
	if c.APIBase != nil {
		base = c.APIBase
	}
	parts := RepoPath(repoURL)
	switch kind {
	case GitHub:
		if len(parts) < 2 {
			return false, false, fmt.Errorf("repository url %q has no owner/repo", repoURL)
		}
		return c.github(ctx, base(kind, host)+"/repos/"+parts[len(parts)-2]+"/"+parts[len(parts)-1], token)
	case GitLab:
		if len(parts) < 2 {
			return false, false, fmt.Errorf("repository url %q has no group/project path", repoURL)
		}
		return c.gitlab(ctx, base(kind, host)+"/projects/"+url.PathEscape(strings.Join(parts, "/")), token)
	default:
		return false, false, fmt.Errorf("unknown forge %q", kind)
	}
}

func (c *Client) get(ctx context.Context, endpoint, token, accept string) (*http.Response, error) {
	// The endpoint is the operator's data repository under the forge's API
	// base, never anything a visitor supplied.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil) //nolint:gosec // see above
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "aeman-sales")
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	return hc.Do(req) //nolint:gosec // see above
}

// refusal reads the statuses both forges share: hidden is no access, a
// refused token is ErrBadToken, anything else not 2xx is an error.
func refusal(resp *http.Response) (done bool, err error) {
	switch {
	case resp.StatusCode == http.StatusTooManyRequests,
		resp.StatusCode == http.StatusForbidden && (resp.Header.Get("Retry-After") != "" || resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("RateLimit-Remaining") == "0"):
		return true, fmt.Errorf("the forge is rate-limiting: %s", resp.Status)
	case resp.StatusCode == http.StatusNotFound, resp.StatusCode == http.StatusForbidden:
		return true, nil
	case resp.StatusCode == http.StatusUnauthorized:
		return true, ErrBadToken
	case resp.StatusCode/100 != 2:
		return true, fmt.Errorf("the forge answered %s", resp.Status)
	}
	return false, nil
}

func decode(resp *http.Response, v any) error {
	defer func() { _ = resp.Body.Close() }()
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(v)
}

func (c *Client) github(ctx context.Context, endpoint, token string) (read, write bool, err error) {
	resp, err := c.get(ctx, endpoint, token, "application/vnd.github+json")
	if err != nil {
		return false, false, err
	}
	if done, err := refusal(resp); done {
		_ = resp.Body.Close()
		return false, false, err
	}
	var body struct {
		Permissions struct {
			Admin    bool `json:"admin"`
			Maintain bool `json:"maintain"`
			Push     bool `json:"push"`
			Triage   bool `json:"triage"`
			Pull     bool `json:"pull"`
		} `json:"permissions"`
	}
	if err := decode(resp, &body); err != nil {
		return false, false, err
	}
	p := body.Permissions
	return p.Pull || p.Triage || p.Push || p.Maintain || p.Admin, p.Push || p.Maintain || p.Admin, nil
}

func (c *Client) gitlab(ctx context.Context, endpoint, token string) (read, write bool, err error) {
	resp, err := c.get(ctx, endpoint, token, "application/json")
	if err != nil {
		return false, false, err
	}
	if done, err := refusal(resp); done {
		_ = resp.Body.Close()
		return false, false, err
	}
	var body struct {
		Visibility  string `json:"visibility"`
		Permissions struct {
			Project *struct {
				AccessLevel int `json:"access_level"`
			} `json:"project_access"`
			Group *struct {
				AccessLevel int `json:"access_level"`
			} `json:"group_access"`
		} `json:"permissions"`
	}
	if err := decode(resp, &body); err != nil {
		return false, false, err
	}
	level := 0
	if p := body.Permissions.Project; p != nil && p.AccessLevel > level {
		level = p.AccessLevel
	}
	if g := body.Permissions.Group; g != nil && g.AccessLevel > level {
		level = g.AccessLevel
	}
	read = level >= gitlabReporter || body.Visibility == "public" || body.Visibility == "internal"
	return read, level >= gitlabDeveloper, nil
}
