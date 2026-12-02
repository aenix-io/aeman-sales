// Package server is the extension's HTTP surface (design/extensions.md):
// the UI under /x/<name>/, the REST API under /api/x/<name>/, the MCP
// endpoint at /mcp, the discovery document and the health check. Every
// request but the last two carries aeman's signed identity; access is the
// visitor's own right on the sales data repository, asked of the forge with
// the token aeman forwards.
package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aenix-io/aeman-sales/internal/api"
	"github.com/aenix-io/aeman-sales/internal/forge"
	"github.com/aenix-io/aeman-sales/internal/identity"
	"github.com/aenix-io/aeman-sales/internal/mcptools"
	"github.com/aenix-io/aeman-sales/internal/service"
)

// The headers aeman forwards beside the identity.
const (
	HeaderForgeToken = "X-Aeman-Forge-Token" //nolint:gosec // a header name, not a credential
	HeaderForge      = "X-Aeman-Forge"
	HeaderForgeHost  = "X-Aeman-Forge-Host"
)

// RightsTTL is how long the forge's answer about the data repository is
// trusted: a revoked seat stops working within it.
const RightsTTL = 2 * time.Minute

// maxBody caps a request body; aeman caps it first, this holds when the
// extension is reached directly.
const maxBody = 16 << 20

// Asker answers what a forge token may do with a repository.
type Asker interface {
	Access(ctx context.Context, kind forge.Kind, token, repoURL string) (read, write bool, err error)
}

// Config is what the server needs besides the service.
type Config struct {
	// Name is the extension's name: the identity's aud and the discovery
	// document's name. It must be the name aeman registers the extension
	// under; the paths are /x/sales/ and /api/x/sales/ whatever it is (the
	// UI is built for that base), so a name other than sales needs a
	// rebuilt UI and API prefix.
	Name string
	// Title is the header link's text.
	Title string
	// RepoURL is the sales data repository; access is decided against it.
	RepoURL string
	// Secret is AEMAN_EXTENSION_SECRET.
	Secret []byte
	// DevLogin, when set, skips the identity and grants that login read and
	// write: a local demo without aeman. The caller refuses it off loopback.
	DevLogin string
	// Forge asks the forge; nil is the public forges over the default client.
	Forge Asker
	// UI is the built frontend (web/dist); nil serves a note instead.
	UI fs.FS
	// Health reports the store's last sync failure, nil when in step.
	Health func() error
	Logger *slog.Logger
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// PublicURL is aeman's address as visitors reach it: the mailbox
	// sign-in returns there. Empty reads it from each request.
	PublicURL string
	// HookUser and HookPassword guard POST /hooks/pipedrive (Pipedrive's
	// webhook HTTP basic auth); without a password the route is off.
	HookUser     string
	HookPassword string
}

// Server serves the extension.
type Server struct {
	cfg      Config
	svc      *service.Service
	verifier *identity.Verifier
	handler  http.Handler

	mu     sync.Mutex
	rights map[string]rights // by login and token hash
}

type rights struct {
	read, write bool
	at          time.Time
}

// New builds the server over the service.
func New(cfg Config, svc *service.Service) *Server {
	if cfg.Name == "" {
		cfg.Name = "sales"
	}
	if cfg.Title == "" {
		cfg.Title = "Sales"
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Forge == nil {
		cfg.Forge = &forge.Client{HTTP: &http.Client{Timeout: 15 * time.Second}}
	}
	s := &Server{
		cfg:      cfg,
		svc:      svc,
		verifier: &identity.Verifier{Secret: cfg.Secret, Audience: cfg.Name, Now: cfg.Now},
		rights:   map[string]rights{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /.well-known/aeman-extension", s.wellKnown)
	h := api.NewHandler(svc, s.visitor)
	h.PublicURL = cfg.PublicURL
	h.Register(mux)
	mux.HandleFunc("POST /hooks/pipedrive", s.pipedriveHook)
	mux.Handle("/mcp", s.mcpHandler())
	s.registerUI(mux)
	s.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		}
		mux.ServeHTTP(w, r)
	})
	return s
}

// Handler is the server's HTTP handler.
func (s *Server) Handler() http.Handler { return s.handler }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	out := map[string]string{"status": "ok"}
	if s.cfg.Health != nil {
		if err := s.cfg.Health(); err != nil {
			// The clone still serves; the sync retries. Said, not failed.
			out["sync"] = err.Error()
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// Discovery is the document aeman reads at start and every five minutes.
type Discovery struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Entry string `json:"entry"`
}

func (s *Server) wellKnown(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, Discovery{Name: s.cfg.Name, Title: s.cfg.Title, Entry: "/x/sales/"})
}

// visitor decides who calls and what they may do: the signed identity
// names them, the forwarded forge token is asked about the data
// repository. No token is no access, not an error: aeman forwards it only
// to the extensions listed in AEMAN_EXTENSION_TOKENS.
func (s *Server) visitor(r *http.Request) (service.Visitor, error) {
	if s.cfg.DevLogin != "" {
		return service.Visitor{Login: s.cfg.DevLogin, CanRead: true, CanWrite: true}, nil
	}
	c, err := s.verifier.FromRequest(r)
	if err != nil {
		return service.Visitor{}, err
	}
	v := service.Visitor{Login: c.Login}
	token := strings.TrimSpace(r.Header.Get(HeaderForgeToken))
	if token == "" {
		return v, nil
	}
	kind, ok := s.forgeOf(r)
	if !ok {
		// The token is for another forge than the one the data lives on.
		return v, nil
	}
	read, write, err := s.access(r.Context(), c.Login, token, kind)
	if err != nil {
		return v, err
	}
	v.CanRead, v.CanWrite = read, read && write
	return v, nil
}

// forgeOf is the kind of forge to ask, and whether the visitor's token
// belongs to the forge the data repository lives on: the token is only
// ever sent to the data repository's own host.
func (s *Server) forgeOf(r *http.Request) (forge.Kind, bool) {
	repoHost := forge.Host(s.cfg.RepoURL)
	if h := strings.ToLower(strings.TrimSpace(r.Header.Get(HeaderForgeHost))); h != "" && h != repoHost {
		return "", false
	}
	switch forge.Kind(strings.ToLower(strings.TrimSpace(r.Header.Get(HeaderForge)))) {
	case forge.GitLab:
		return forge.GitLab, true
	case forge.GitHub:
		return forge.GitHub, true
	}
	if repoHost == "github.com" {
		return forge.GitHub, true
	}
	return forge.GitLab, true
}

// access asks the forge, cached per login and token for RightsTTL.
func (s *Server) access(ctx context.Context, login, token string, kind forge.Kind) (read, write bool, err error) {
	sum := sha256.Sum256([]byte(token))
	key := login + "\x00" + hex.EncodeToString(sum[:8])
	now := s.cfg.Now()
	s.mu.Lock()
	r, ok := s.rights[key]
	s.mu.Unlock()
	if ok && now.Sub(r.at) <= RightsTTL {
		return r.read, r.write, nil
	}
	read, write, err = s.cfg.Forge.Access(ctx, kind, token, s.cfg.RepoURL)
	if err != nil {
		return false, false, err
	}
	s.mu.Lock()
	s.rights[key] = rights{read: read, write: write, at: now}
	s.mu.Unlock()
	return read, write, nil
}

// mcpHandler serves the sales tools, stateless (every request stands on
// its own), to a caller aeman vouches for: aeman's OAuth guards
// /mcp/x/sales and forwards the identity like on any other path.
func (s *Server) mcpHandler() http.Handler {
	type visitorKey struct{}
	inner := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		v, _ := r.Context().Value(visitorKey{}).(service.Visitor)
		srv := mcp.NewServer(&mcp.Implementation{Name: "aeman-sales", Version: "1"}, nil)
		mcptools.AddTools(srv, s.svc, func(context.Context) (service.Visitor, error) { return v, nil })
		return srv
	}, &mcp.StreamableHTTPOptions{
		Stateless: true,
		// Behind aeman's proxy every request arrives with aeman's Host; the
		// DNS-rebinding guard protects an unauthenticated local server, and
		// nothing here answers without a signed identity.
		DisableLocalhostProtection: true,
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v, err := s.visitor(r)
		if err != nil {
			api.WriteProblem(w, http.StatusUnauthorized, "notAuthenticated", "not authenticated: "+err.Error())
			return
		}
		inner.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), visitorKey{}, v)))
	})
}

// ErrNotLoopback refuses a dev login on an address others can reach.
var ErrNotLoopback = errors.New("--dev-login grants read and write without a sign-in; it is refused unless --listen is a loopback address")

// IsLoopback reports whether a listen address only takes local connections.
func IsLoopback(listen string) bool {
	host := listen
	if i := strings.LastIndex(listen, ":"); i >= 0 {
		host = listen[:i]
	}
	host = strings.Trim(host, "[]")
	switch {
	case host == "localhost", host == "::1":
		return true
	case strings.HasPrefix(host, "127."):
		return true
	}
	return false
}
