// Command aeman-sales is the sales extension of aeman: account-based
// outreach over a private git repository, shown inside aeman under
// /x/sales/ (design/extensions.md in the aeman docs, docs/deploy.md here).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/aenix-io/aeman-sales/internal/pipedrive"
	"github.com/aenix-io/aeman-sales/internal/secretbox"
	"github.com/aenix-io/aeman-sales/internal/server"
	"github.com/aenix-io/aeman-sales/internal/service"
	"github.com/aenix-io/aeman-sales/internal/store"
	"github.com/aenix-io/aeman-sales/web"
	"github.com/aenix-io/aeman/pkg/gitstore"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Getenv, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "aeman-sales:", err)
		os.Exit(1)
	}
}

func usage(w io.Writer) {
	_, _ = fmt.Fprint(w, `aeman-sales — the sales extension of aeman

Usage:
  aeman-sales serve [flags]    serve the UI, the API and MCP
  aeman-sales version          print the version

Run "aeman-sales serve -h" for the flags and the environment.
`)
}

func run(args []string, env func(string) string, stderr io.Writer) error {
	if len(args) == 0 {
		usage(stderr)
		return nil
	}
	switch args[0] {
	case "serve":
		cfg, err := parseServe(args[1:], env, stderr)
		if err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		return serve(cfg)
	case "version", "--version", "-v":
		_, _ = fmt.Fprintln(stderr, version)
		return nil
	case "help", "-h", "--help":
		usage(stderr)
		return nil
	default:
		usage(stderr)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

// serveConfig is everything serve needs, flags and environment read.
type serveConfig struct {
	Listen    string
	RepoURL   string
	DataDir   string
	Name      string
	DevLogin  string
	GitToken  string
	Secret    string
	Committer gitstore.Identity
	// AuthorEmail is a template with {login}: a commit's author address.
	AuthorEmail       string
	PipedriveToken    string
	PipedriveDomain   string
	PipedriveReadOnly bool
	Location          *time.Location
	SyncInterval      time.Duration
	// v3: the connectors, the sealing key and the sequence executor.
	ApolloKey          string
	ClayKey            string
	MailReachKey       string
	MailReachWorkspace string
	GoogleClientID     string
	GoogleClientSecret string
	SecretKey          string
	PublicURL          string
	HookUser           string
	HookPassword       string
	SequenceInterval   time.Duration
	// DevFakeConnectors puts the fakes in place of every outside service:
	// a local demo, loopback only.
	DevFakeConnectors bool
}

// parseServe reads the flags, falling back to the environment; the
// secrets come from the environment only, kept out of `ps`.
func parseServe(args []string, env func(string) string, stderr io.Writer) (serveConfig, error) {
	pick := func(k, def string) string {
		if v := strings.TrimSpace(env(k)); v != "" {
			return v
		}
		return def
	}
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var c serveConfig
	fs.StringVar(&c.Listen, "listen", pick("AEMAN_SALES_LISTEN", "127.0.0.1:8790"), "address to listen on (AEMAN_SALES_LISTEN)")
	fs.StringVar(&c.RepoURL, "data-repo", pick("AEMAN_SALES_REPO", ""), "the private sales data repository, HTTPS clone URL (AEMAN_SALES_REPO)")
	fs.StringVar(&c.DataDir, "data", pick("AEMAN_SALES_DATA", "data"), "where the clone lives (AEMAN_SALES_DATA)")
	fs.StringVar(&c.Name, "name", pick("AEMAN_SALES_NAME", "sales"), "the extension's name in aeman's AEMAN_EXTENSIONS: the identity's audience")
	fs.StringVar(&c.DevLogin, "dev-login", "", "skip aeman's identity and grant this login read and write (loopback --listen only; a local demo)")
	committer := fs.String("committer", pick("AEMAN_COMMITTER", "aeman-sales <aeman-sales@localhost>"), "the commits' committer, \"Name <email>\" (AEMAN_COMMITTER)")
	fs.StringVar(&c.AuthorEmail, "author-email", pick("AEMAN_AUTHOR_EMAIL", ""), "a commit author's address, {login} replaced (AEMAN_AUTHOR_EMAIL)")
	fs.DurationVar(&c.SyncInterval, "sync-interval", time.Minute, "how often to push and fetch")
	seqDefault := 5 * time.Minute
	if v, err := time.ParseDuration(pick("AEMAN_SEQUENCE_INTERVAL", "")); err == nil && v > 0 {
		seqDefault = v
	}
	fs.DurationVar(&c.SequenceInterval, "sequence-interval", seqDefault, "how often the sequences run: replies read, drafts made, approved mail sent (AEMAN_SEQUENCE_INTERVAL)")
	fs.BoolVar(&c.DevFakeConnectors, "dev-fake-connectors", false, "fakes in place of Apollo, Clay, Gmail, MailReach and Pipedrive (loopback --listen only; a local demo)")
	fs.Usage = func() {
		_, _ = fmt.Fprint(stderr, `Usage: aeman-sales serve [flags]

Environment (secrets are read from the environment only):
  AEMAN_SALES_GIT_TOKEN     the server's credential for the data repository
  AEMAN_EXTENSION_SECRET    the HMAC key shared with aeman
  AEMAN_PIPEDRIVE_TOKEN     Pipedrive API token (optional)
  AEMAN_PIPEDRIVE_DOMAIN    Pipedrive company domain, e.g. acme for acme.pipedrive.com
  AEMAN_PIPEDRIVE_READONLY  any value but empty, 0, false or no: read Pipedrive, refuse the hand-over
  AEMAN_TZ                  the IANA time zone "today" is read in (default: the system's)
  AEMAN_APOLLO_KEY          Apollo API key: enrichment (optional)
  AEMAN_CLAY_KEY            Clay API key: enrichment through Clay routines (optional)
  AEMAN_GOOGLE_CLIENT_ID    the Google OAuth client mailboxes sign in with (optional)
  AEMAN_GOOGLE_CLIENT_SECRET
  AEMAN_SALES_SECRET_KEY    seals the mailboxes' tokens in the data repository (64 hex digits)
  AEMAN_MAILREACH_KEY       MailReach API key: mailbox warm-up (optional)
  AEMAN_MAILREACH_WORKSPACE MailReach email workspace id the mailboxes are imported into
  AEMAN_PUBLIC_URL          aeman's address as visitors reach it, for the mailbox sign-in's return
  AEMAN_PIPEDRIVE_WEBHOOK_USER, AEMAN_PIPEDRIVE_WEBHOOK_PASSWORD
                            the basic auth of Pipedrive's webhooks to POST /hooks/pipedrive

Flags:
`)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if fs.NArg() > 0 {
		return c, fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	var err error
	if c.Committer, err = parseCommitter(*committer); err != nil {
		return c, err
	}
	c.Name = strings.TrimSpace(c.Name)
	if !validName(c.Name) {
		return c, fmt.Errorf("--name %q: want [a-z][a-z0-9-]*", c.Name)
	}
	c.RepoURL = strings.TrimSpace(c.RepoURL)
	if c.RepoURL == "" {
		return c, errors.New("no data repository: set --data-repo or AEMAN_SALES_REPO")
	}
	c.DevLogin = strings.TrimSpace(c.DevLogin)
	if c.DevLogin != "" && !server.IsLoopback(c.Listen) {
		return c, server.ErrNotLoopback
	}
	c.GitToken = env("AEMAN_SALES_GIT_TOKEN")
	c.Secret = env("AEMAN_EXTENSION_SECRET")
	if c.Secret == "" && c.DevLogin == "" {
		return c, errors.New("AEMAN_EXTENSION_SECRET is not set: without it no identity aeman signs can be verified")
	}
	c.PipedriveToken = env("AEMAN_PIPEDRIVE_TOKEN")
	c.PipedriveDomain = env("AEMAN_PIPEDRIVE_DOMAIN")
	c.PipedriveReadOnly = yes(env("AEMAN_PIPEDRIVE_READONLY"))
	if c.DevFakeConnectors && !server.IsLoopback(c.Listen) {
		return c, errors.New("--dev-fake-connectors stands fakes in for every outside service; it is refused unless --listen is a loopback address")
	}
	c.ApolloKey, c.ClayKey, c.MailReachKey = env("AEMAN_APOLLO_KEY"), env("AEMAN_CLAY_KEY"), env("AEMAN_MAILREACH_KEY")
	c.MailReachWorkspace = env("AEMAN_MAILREACH_WORKSPACE")
	c.GoogleClientID, c.GoogleClientSecret = env("AEMAN_GOOGLE_CLIENT_ID"), env("AEMAN_GOOGLE_CLIENT_SECRET")
	c.SecretKey, c.PublicURL = env("AEMAN_SALES_SECRET_KEY"), strings.TrimSpace(env("AEMAN_PUBLIC_URL"))
	c.HookUser, c.HookPassword = env("AEMAN_PIPEDRIVE_WEBHOOK_USER"), env("AEMAN_PIPEDRIVE_WEBHOOK_PASSWORD")
	if c.SecretKey != "" {
		if _, err := secretbox.New(c.SecretKey); err != nil {
			return c, err
		}
	}
	if (c.GoogleClientID == "") != (c.GoogleClientSecret == "") {
		return c, errors.New("set both AEMAN_GOOGLE_CLIENT_ID and AEMAN_GOOGLE_CLIENT_SECRET, or neither")
	}
	c.Location = time.Local
	if tz := strings.TrimSpace(env("AEMAN_TZ")); tz != "" {
		if c.Location, err = time.LoadLocation(tz); err != nil {
			return c, fmt.Errorf("AEMAN_TZ: %w", err)
		}
	}
	return c, nil
}

func validName(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// yes reads a yes/no environment value.
func yes(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v != "" && v != "0" && v != "false" && v != "no"
}

// parseCommitter reads "Name <email>".
func parseCommitter(s string) (gitstore.Identity, error) {
	name, rest, ok := strings.Cut(s, "<")
	email := strings.TrimSuffix(strings.TrimSpace(rest), ">")
	name = strings.TrimSpace(name)
	if !ok || name == "" || email == "" || strings.ContainsAny(email, "<> ") {
		return gitstore.Identity{}, fmt.Errorf("committer %q: want \"Name <email>\"", s)
	}
	return gitstore.Identity{Name: name, Email: email}, nil
}

// gitAuth is the server's credential for the data repository: the
// password of the user each forge takes a token as.
func gitAuth(repoURL, token string) *gitstore.Remote {
	r := &gitstore.Remote{URL: repoURL}
	if token == "" {
		return r
	}
	user := "x-access-token" // GitHub
	if h := strings.ToLower(repoURL); !strings.Contains(h, "github") {
		user = "oauth2" // GitLab
	}
	r.Auth = basicAuth(user, token)
	return r
}

func serve(c serveConfig) error {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	opts := gitstore.Options{Committer: c.Committer}
	if c.AuthorEmail != "" {
		tpl := c.AuthorEmail
		opts.AuthorEmail = func(login string) string { return strings.ReplaceAll(tpl, "{login}", login) }
	}
	openCtx, cancelOpen := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelOpen()
	st, err := store.Open(openCtx, filepath.Join(c.DataDir, "sales"), *gitAuth(c.RepoURL, c.GitToken), opts, log)
	if err != nil {
		return err
	}
	var pd service.Pipedrive
	if c.PipedriveToken != "" {
		pd = pipedrive.New(c.PipedriveToken, c.PipedriveDomain)
	}
	svc := service.NewService(st, pd)
	svc.Location = c.Location
	svc.PipedriveReadOnly = c.PipedriveReadOnly
	if err := wireV3(c, svc, st, pd, log); err != nil {
		return err
	}

	ui, err := web.DistFS()
	if err != nil {
		return err
	}
	srv := server.New(server.Config{
		Name:     c.Name,
		RepoURL:  c.RepoURL,
		Secret:   []byte(c.Secret),
		DevLogin: c.DevLogin,
		UI:       ui,
		Health:   st.Err,
		Logger:   log,

		PublicURL:    c.PublicURL,
		HookUser:     c.HookUser,
		HookPassword: c.HookPassword,
	}, svc)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	syncDone := make(chan struct{})
	go func() {
		defer close(syncDone)
		st.Run(ctx, c.SyncInterval)
	}()
	seqDone := make(chan struct{})
	go func() {
		defer close(seqDone)
		svc.V3.Exec.Run(ctx, c.SequenceInterval)
	}()

	ln, err := net.Listen("tcp", c.Listen)
	if err != nil {
		return err
	}
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- hs.Serve(ln) }()
	if c.DevLogin != "" {
		log.Warn("dev login: every visitor is " + c.DevLogin + " with read and write")
	}
	if c.DevFakeConnectors {
		log.Warn("dev fake connectors: no outside service is called; mail goes nowhere")
	}
	log.Info("aeman-sales listening", "addr", "http://"+ln.Addr().String()+"/x/sales/", "repo", c.RepoURL, "version", version)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = hs.Shutdown(shutCtx)
	<-syncDone
	<-seqDone
	// Push what was written before going.
	if err := st.Sync(shutCtx); err != nil {
		log.Warn("the last push failed; the commits stay in the clone", "err", err)
	}
	return nil
}
