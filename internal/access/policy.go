// Package access adapts aeman's additive roles and bindings to one namespace.
package access

import (
	"errors"
	"slices"
	"strings"
)

// User maps provider identities to one stable author id.
type User struct {
	GitHub string   `json:"github,omitempty" yaml:"github,omitempty"`
	Emails []string `json:"emails,omitempty" yaml:"emails,omitempty"`
}

// Role grants verbs in the application's single namespace.
type Role struct {
	Verbs []string `json:"verbs" yaml:"verbs"`
}

// Binding grants a role to users or verified groups.
type Binding struct {
	Role   string   `json:"role" yaml:"role"`
	Users  []string `json:"users,omitempty" yaml:"users,omitempty"`
	Groups []string `json:"groups,omitempty" yaml:"groups,omitempty"`
}

// Policy is stored at access/policy.yaml in the data repository.
type Policy struct {
	Users    map[string]User `json:"users" yaml:"users"`
	Admins   []string        `json:"admins" yaml:"admins"`
	Bindings []Binding       `json:"bindings" yaml:"bindings"`
	Roles    map[string]Role `json:"roles" yaml:"roles"`
}

// Grant is the current effective access for a principal.
type Grant struct {
	User     string `json:"user"`
	Admitted bool   `json:"admitted"`
	View     bool   `json:"view"`
	Edit     bool   `json:"edit"`
	Admin    bool   `json:"admin"`
}

func (p Policy) role(name string) (Role, bool) {
	switch name {
	case "viewer":
		return Role{[]string{"view"}}, true
	case "editor":
		return Role{[]string{"view", "edit"}}, true
	}
	r, ok := p.Roles[name]
	return r, ok
}
func fallback(principal string) string {
	if strings.HasPrefix(principal, "github:") {
		return strings.TrimPrefix(principal, "github:")
	}
	email := strings.TrimPrefix(principal, "oidc:")
	local, _, _ := strings.Cut(email, "@")
	return "oidc:" + local
}

// Resolve recomputes admission and additive verbs from the current policy.
func (p Policy) Resolve(principal string, emails, groups, bootstrap []string) Grant {
	g := Grant{}
	for id, u := range p.Users {
		if u.GitHub != "" && principal == "github:"+strings.ToLower(u.GitHub) {
			g.User = id
			g.Admitted = true
		}
		for _, email := range u.Emails {
			if slices.Contains(emails, strings.ToLower(email)) {
				g.User = id
				g.Admitted = true
			}
		}
	}
	if slices.Contains(bootstrap, principal) {
		g.Admitted = true
		g.Admin = true
	}
	if g.User != "" && slices.Contains(p.Admins, g.User) {
		g.Admin = true
	}
	fullAdmin := g.Admin
	matched := append([]string(nil), groups...)
	for _, email := range emails {
		_, domain, ok := strings.Cut(email, "@")
		if ok {
			matched = append(matched, "domain:"+strings.ToLower(domain))
		}
	}
	for _, b := range p.Bindings {
		applies := g.User != "" && slices.Contains(b.Users, g.User)
		for _, group := range b.Groups {
			if slices.Contains(matched, group) {
				applies = true
				g.Admitted = true
			}
		}
		if !applies {
			continue
		}
		role, ok := p.role(b.Role)
		if !ok {
			continue
		}
		for _, verb := range role.Verbs {
			switch verb {
			case "view":
				g.View = true
			case "edit":
				g.View = true
				g.Edit = true
			case "admin":
				g.Admin = true
			}
		}
	}
	if !g.Admitted {
		return Grant{}
	}
	if g.User == "" {
		g.User = fallback(principal)
	}
	if fullAdmin {
		g.View = true
		g.Edit = true
	}
	return g
}

// Validate rejects unknown references, ambiguous identities and admin lockout.
func (p Policy) Validate(bootstrap []string) error {
	identities := map[string]bool{}
	for id, u := range p.Users {
		if id == "" || strings.ContainsAny(id, " /\\\n\r") {
			return errors.New("invalid user id")
		}
		ids := []string{}
		if u.GitHub != "" {
			ids = append(ids, "github:"+strings.ToLower(u.GitHub))
		}
		for _, email := range u.Emails {
			if !strings.Contains(email, "@") {
				return errors.New("invalid email identity")
			}
			ids = append(ids, "email:"+strings.ToLower(email))
		}
		if len(ids) == 0 {
			return errors.New("user needs an identity")
		}
		for _, identity := range ids {
			if identities[identity] {
				return errors.New("duplicate identity")
			}
			identities[identity] = true
		}
	}
	for _, id := range p.Admins {
		if _, ok := p.Users[id]; !ok {
			return errors.New("unknown admin")
		}
	}
	if len(p.Admins) == 0 && len(bootstrap) == 0 {
		return errors.New("policy would lock out every admin")
	}
	for name, r := range p.Roles {
		for _, v := range r.Verbs {
			if v != "view" && v != "edit" && v != "admin" {
				return errors.New("unknown verb")
			}
		}
		if name == "viewer" && !slices.Equal(r.Verbs, []string{"view"}) {
			return errors.New("cannot redefine viewer")
		}
		if name == "editor" && !slices.Equal(r.Verbs, []string{"view", "edit"}) {
			return errors.New("cannot redefine editor")
		}
	}
	for _, b := range p.Bindings {
		if _, ok := p.role(b.Role); !ok {
			return errors.New("unknown role")
		}
		for _, id := range b.Users {
			if _, ok := p.Users[id]; !ok {
				return errors.New("unknown user")
			}
		}
		for _, g := range b.Groups {
			prefix, value, ok := strings.Cut(g, ":")
			if !ok || value == "" || (prefix != "domain" && prefix != "github-org") {
				return errors.New("invalid group")
			}
		}
	}
	return nil
}
