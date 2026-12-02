package server

import (
	"crypto/subtle"
	"io"
	"net/http"

	"github.com/aenix-io/aeman-sales/internal/api"
	"github.com/aenix-io/aeman-sales/internal/service"
)

// pipedriveHook takes Pipedrive's deal webhooks (v2 change, or v1 updated)
// to learn a handed-over deal's stage. Pipedrive calls the extension
// directly, not through aeman, so the route is guarded by the webhook's
// HTTP basic auth (AEMAN_PIPEDRIVE_WEBHOOK_USER and _PASSWORD) and is off
// without them.
func (s *Server) pipedriveHook(w http.ResponseWriter, r *http.Request) {
	if s.cfg.HookPassword == "" {
		api.WriteProblem(w, http.StatusNotFound, "unknownRoute", "Pipedrive webhooks are not switched on")
		return
	}
	user, pass, ok := r.BasicAuth()
	if !ok || subtle.ConstantTimeCompare([]byte(user), []byte(s.cfg.HookUser)) != 1 ||
		subtle.ConstantTimeCompare([]byte(pass), []byte(s.cfg.HookPassword)) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="aeman-sales"`)
		api.WriteProblem(w, http.StatusUnauthorized, "notAuthenticated", "the webhook's credentials do not match")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		api.WriteProblem(w, http.StatusBadRequest, "badBody", "the body could not be read")
		return
	}
	changed, err := s.svc.PipedriveWebhook(raw)
	if err != nil {
		if e, ok := service.AsError(err); ok {
			api.WriteProblem(w, e.Status, e.Code, e.Detail)
			return
		}
		s.cfg.Logger.Warn("pipedrive webhook", "err", err)
		api.WriteProblem(w, http.StatusInternalServerError, "internal", "the change could not be recorded")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"changed": changed})
}
