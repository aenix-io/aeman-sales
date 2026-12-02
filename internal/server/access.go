package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/aenix-io/aemarket/internal/access"
	"github.com/aenix-io/aemarket/internal/api"
	"github.com/aenix-io/aemarket/internal/service"
)

func (s *Server) grant(session persistedSession) (access.Grant, error) {
	p, err := s.svc.AccessPolicy()
	if err != nil {
		return access.Grant{}, err
	}
	return p.Resolve(session.Principal, session.Emails, session.Groups, s.cfg.Admins), nil
}
func (s *Server) admitted(session persistedSession) bool {
	g, err := s.grant(session)
	return err == nil && g.Admitted
}
func (s *Server) visitor(r *http.Request) (service.Visitor, error) {
	if s.cfg.DevLogin != "" {
		return service.Visitor{Login: s.cfg.DevLogin, CanRead: true, CanWrite: true, CanAdmin: true}, nil
	}
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return service.Visitor{}, errors.New("sign-in required")
	}
	session, ok := s.refreshSession(r.Context(), cookie.Value)
	if !ok || session.Bearer {
		return service.Visitor{}, errors.New("sign-in required")
	}
	g, err := s.grant(session)
	if err != nil {
		return service.Visitor{}, errors.New("access unavailable")
	}
	return service.Visitor{Login: g.User, CanRead: g.View, CanWrite: g.Edit, CanAdmin: g.Admin}, nil
}
func (s *Server) registerAccess(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/access/policy", s.accessPolicy)
	mux.HandleFunc("PUT /api/access/policy", s.accessPolicy)
	mux.HandleFunc("GET /api/access/review", s.accessReview)
}
func (s *Server) admin(w http.ResponseWriter, r *http.Request) (service.Visitor, bool) {
	v, err := s.visitor(r)
	if err != nil {
		api.WriteProblem(w, 401, "notAuthenticated", "sign-in required")
		return v, false
	}
	if !v.CanAdmin {
		api.WriteProblem(w, 403, "adminRequired", "admin access required")
		return v, false
	}
	return v, true
}
func (s *Server) accessPolicy(w http.ResponseWriter, r *http.Request) {
	v, ok := s.admin(w, r)
	if !ok {
		return
	}
	if r.Method == "PUT" {
		var p access.Policy
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if dec.Decode(&p) != nil {
			api.WriteProblem(w, 422, "invalidPolicy", "invalid access policy")
			return
		}
		if err := p.Validate(s.cfg.Admins); err != nil {
			api.WriteProblem(w, 422, "invalidPolicy", err.Error())
			return
		}
		if err := s.svc.SetAccessPolicy(v.Login, p); err != nil {
			api.WriteProblem(w, 500, "policyFailed", "could not save access policy")
			return
		}
	}
	p, err := s.svc.AccessPolicy()
	if err != nil {
		api.WriteProblem(w, 500, "policyFailed", "could not read access policy")
		return
	}
	writeJSON(w, 200, p)
}
func (s *Server) accessReview(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.admin(w, r); !ok {
		return
	}
	p, err := s.svc.AccessPolicy()
	if err != nil {
		api.WriteProblem(w, 500, "policyFailed", "could not read access policy")
		return
	}
	review := map[string]access.Grant{}
	for id, u := range p.Users {
		principal := "github:" + strings.ToLower(u.GitHub)
		if u.GitHub == "" && len(u.Emails) > 0 {
			principal = "oidc:" + strings.ToLower(u.Emails[0])
		}
		review[id] = p.Resolve(principal, u.Emails, nil, s.cfg.Admins)
	}
	writeJSON(w, 200, map[string]any{"users": review, "bindings": p.Bindings, "bootstrap_admins": s.cfg.Admins})
}

func adminPath(path string) bool {
	part := strings.Split(strings.TrimPrefix(path, "/api/"), "/")[0]
	return slices.Contains([]string{"settings", "mailboxes", "connectors", "access"}, part) || strings.HasSuffix(path, "/approve")
}

func (s *Server) guardAPI(w http.ResponseWriter, r *http.Request) bool {
	v, err := s.visitor(r)
	if err != nil {
		api.WriteProblem(w, 401, "notAuthenticated", "sign-in required")
		return false
	}
	if !v.CanRead {
		api.WriteProblem(w, 403, "noAccess", "view access required")
		return false
	}
	write := r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS"
	if write && s.cfg.DevLogin == "" && !s.sameOrigin(r) {
		api.WriteProblem(w, 403, "originRefused", "origin refused")
		return false
	}
	if write && !v.CanWrite {
		api.WriteProblem(w, 403, "readOnly", "edit access required")
		return false
	}
	if adminPath(r.URL.Path) && !v.CanAdmin {
		api.WriteProblem(w, 403, "adminRequired", "admin access required")
		return false
	}
	return true
}
