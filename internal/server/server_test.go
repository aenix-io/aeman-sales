package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/aenix-io/aeman-sales/internal/forge"
	"github.com/aenix-io/aeman-sales/internal/identity"
	"github.com/aenix-io/aeman-sales/internal/salestest"
	"github.com/aenix-io/aeman-sales/internal/server"
)

// The extension as aeman reaches it: every request carries a signed
// identity and, for this extension, the visitor's forge token; the forge
// says what that token may do with the data repository.

const dataRepo = "https://github.com/aenix-org/sales-data.git"

var secret = []byte("extension-secret")

// fakeForge answers by token and counts the questions.
type fakeForge struct {
	mu      sync.Mutex
	answers map[string][2]bool
	asked   []string
}

func (f *fakeForge) Access(_ context.Context, kind forge.Kind, token, repoURL string) (bool, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, string(kind)+" "+token+" "+repoURL)
	a := f.answers[token]
	return a[0], a[1], nil
}

func (f *fakeForge) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.asked)
}

type harness struct {
	t     *testing.T
	srv   *httptest.Server
	forge *fakeForge
	now   time.Time
	fix   *salestest.Fixture
}

func newHarness(t *testing.T, devLogin string) *harness {
	t.Helper()
	h := &harness{t: t, now: time.Unix(1_800_000_000, 0), fix: salestest.New(t),
		forge: &fakeForge{answers: map[string][2]bool{"writer-token": {true, true}, "reader-token": {true, false}}}}
	ui := fstest.MapFS{
		"index.html":      {Data: []byte(`<!doctype html><title>sales</title><script src="/x/sales/assets/app-1.js"></script>`)},
		"assets/app-1.js": {Data: []byte(`console.log("app")`)},
		"favicon.svg":     {Data: []byte(`<svg/>`)},
	}
	s := server.New(server.Config{
		Name: "sales", RepoURL: dataRepo, Secret: secret, DevLogin: devLogin,
		Forge: h.forge, UI: ui, Health: h.fix.Store.Err,
		Now: func() time.Time { return h.now },
	}, h.fix.Svc)
	h.srv = httptest.NewServer(s.Handler())
	t.Cleanup(h.srv.Close)
	return h
}

// as is the headers aeman sets for a signed-in visitor with a forge token.
func (h *harness) as(login, token string) http.Header {
	hd := http.Header{}
	hd.Set(identity.Header, identity.Sign(secret, identity.Claims{Login: login, Exp: h.now.Unix() + 60, Aud: "sales"}))
	if token != "" {
		hd.Set(server.HeaderForgeToken, token)
		hd.Set(server.HeaderForge, "github")
		hd.Set(server.HeaderForgeHost, "github.com")
	}
	return hd
}

func (h *harness) do(method, path string, hd http.Header, body any) (int, map[string]any, string) {
	h.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, h.srv.URL+path, rd)
	for k, v := range hd {
		req.Header[k] = v
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if loc := resp.Header.Get("Location"); loc != "" {
		return resp.StatusCode, out, loc
	}
	return resp.StatusCode, out, string(raw)
}

func TestWellKnownAndHealthNeedNoIdentity(t *testing.T) {
	h := newHarness(t, "")
	code, doc, _ := h.do("GET", "/.well-known/aeman-extension", nil, nil)
	if code != http.StatusOK || doc["name"] != "sales" || doc["title"] != "Sales" || doc["entry"] != "/x/sales/" {
		t.Fatalf("discovery: %d %v", code, doc)
	}
	if code, out, _ := h.do("GET", "/healthz", nil, nil); code != http.StatusOK || out["status"] != "ok" {
		t.Fatalf("health: %d %v", code, out)
	}
}

func TestEveryOtherPathRefusesWithoutAVerifiedIdentity(t *testing.T) {
	h := newHarness(t, "")
	wrongKey := http.Header{}
	wrongKey.Set(identity.Header, identity.Sign([]byte("other"), identity.Claims{Login: "tym83", Exp: h.now.Unix() + 60, Aud: "sales"}))
	expired := http.Header{}
	expired.Set(identity.Header, identity.Sign(secret, identity.Claims{Login: "tym83", Exp: h.now.Unix() - 1, Aud: "sales"}))
	otherAud := http.Header{}
	otherAud.Set(identity.Header, identity.Sign(secret, identity.Claims{Login: "tym83", Exp: h.now.Unix() + 60, Aud: "board"}))
	for name, hd := range map[string]http.Header{"missing": nil, "wrong key": wrongKey, "expired": expired, "wrong aud": otherAud} {
		for _, p := range []string{"/api/x/sales/access", "/api/x/sales/state", "/x/sales/", "/x/sales/people/1"} {
			if code, _, _ := h.do("GET", p, hd, nil); code != http.StatusUnauthorized {
				t.Errorf("%s %s: %d, want 401", name, p, code)
			}
		}
		if code, out, _ := h.do("POST", "/mcp", hd, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}); code != http.StatusUnauthorized || out["code"] != "notAuthenticated" {
			t.Errorf("%s /mcp: %d %v", name, code, out)
		}
	}
	if h.forge.count() != 0 {
		t.Fatal("the forge is never asked for a visitor aeman did not vouch for")
	}
}

func TestAccessIsTheVisitorsRightOnTheDataRepository(t *testing.T) {
	h := newHarness(t, "")
	for _, tc := range []struct {
		token       string
		read, write bool
	}{
		{"writer-token", true, true},
		{"reader-token", true, false},
		{"stranger-token", false, false},
		{"", false, false}, // signed in, but aeman forwards no token: no seat
	} {
		code, out, _ := h.do("GET", "/api/x/sales/access", h.as("tym83", tc.token), nil)
		if code != http.StatusOK || out["read"] != tc.read || out["write"] != tc.write {
			t.Errorf("token %q: %d %v", tc.token, code, out)
		}
	}
	if len(h.forge.asked) == 0 || h.forge.asked[0] != "github writer-token "+dataRepo {
		t.Fatalf("the forge is asked about the data repository with the visitor's token: %v", h.forge.asked)
	}
	// A token for another forge host is never sent anywhere.
	hd := h.as("tym83", "writer-token")
	hd.Set(server.HeaderForgeHost, "gitlab.example.com")
	before := h.forge.count()
	if code, out, _ := h.do("GET", "/api/x/sales/access", hd, nil); code != http.StatusOK || out["read"] != false || h.forge.count() != before {
		t.Fatalf("other forge: %d %v asked %d→%d", code, out, before, h.forge.count())
	}
}

func TestTheForgesAnswerIsCachedTwoMinutesPerLoginAndToken(t *testing.T) {
	h := newHarness(t, "")
	ask := func(login, token string) {
		if code, _, _ := h.do("GET", "/api/x/sales/access", h.as(login, token), nil); code != http.StatusOK {
			t.Fatalf("access: %d", code)
		}
	}
	ask("tym83", "writer-token")
	ask("tym83", "writer-token")
	if n := h.forge.count(); n != 1 {
		t.Fatalf("asked %d times within the TTL", n)
	}
	ask("kvaps", "writer-token") // another login: its own question
	ask("tym83", "reader-token") // another token: its own question
	if n := h.forge.count(); n != 3 {
		t.Fatalf("asked %d times, want 3", n)
	}
	h.now = h.now.Add(server.RightsTTL) // the boundary is still fresh
	ask("tym83", "writer-token")
	if n := h.forge.count(); n != 3 {
		t.Fatalf("at exactly the TTL: asked %d", n)
	}
	h.now = h.now.Add(time.Second)
	ask("tym83", "writer-token")
	if n := h.forge.count(); n != 4 {
		t.Fatalf("past the TTL a revoked seat must be re-asked: %d", n)
	}
}

func TestEndToEndThroughTheIdentity(t *testing.T) {
	h := newHarness(t, "")
	writer, reader, stranger := h.as("tym83", "writer-token"), h.as("kvaps", "reader-token"), h.as("x", "stranger-token")

	code, co, _ := h.do("POST", "/api/x/sales/companies", writer, map[string]any{"name": "Acme", "segment": "dream100"})
	if code != http.StatusCreated {
		t.Fatalf("create company: %d %v", code, co)
	}
	code, p, _ := h.do("POST", "/api/x/sales/people", writer, map[string]any{"name": "Anna Berg", "company_id": co["id"]})
	if code != http.StatusCreated {
		t.Fatalf("create person: %d %v", code, p)
	}
	if code, out, _ := h.do("POST", "/api/x/sales/touches", writer, map[string]any{"kind": "comment_post", "person_id": p["id"]}); code != http.StatusCreated || out["by"] != "tym83" {
		t.Fatalf("touch: %d %v — the actor is the signed login", code, out)
	}
	code, st, _ := h.do("GET", "/api/x/sales/state", reader, nil)
	if code != http.StatusOK || st["me"] != "kvaps" || st["can_write"] != false || len(st["companies"].([]any)) != 1 {
		t.Fatalf("state for a reader: %d %v", code, st)
	}
	if code, out, _ := h.do("POST", "/api/x/sales/touches", reader, map[string]any{"kind": "like", "company_id": co["id"]}); code != http.StatusForbidden || out["code"] != "readOnly" {
		t.Fatalf("a reader writes: %d %v", code, out)
	}
	if code, out, _ := h.do("GET", "/api/x/sales/state", stranger, nil); code != http.StatusForbidden || out["code"] != "noSalesAccess" {
		t.Fatalf("a stranger reads: %d %v", code, out)
	}
	if code, out, _ := h.do("GET", "/api/sales/state", writer, nil); code == http.StatusOK {
		t.Fatalf("the old prefix is gone: %d %v", code, out)
	}

	// What was written is committed and pushed to the bare data repository.
	if err := h.fix.Store.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	d := salestest.OpenAt(t, h.fix.Remote).Data()
	if len(d.Companies) != 1 || len(d.People) != 1 || len(d.Touches) != 1 || d.Touches[0].By != "tym83" {
		t.Fatalf("another clone reads %+v", d)
	}

	// The MCP endpoint answers the same visitor, stateless.
	mcpHeaders := writer.Clone()
	mcpHeaders.Set("Accept", "application/json, text/event-stream")
	code, out, body := h.do("POST", "/mcp", mcpHeaders, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": map[string]any{}})
	if code != http.StatusOK || !strings.Contains(body, "sales_today") {
		_ = out
		t.Fatalf("mcp tools/list: %d %s", code, body)
	}
}

func TestTheUIIsServedUnderItsBase(t *testing.T) {
	h := newHarness(t, "")
	hd := h.as("tym83", "writer-token")
	for _, p := range []string{"/x/sales/", "/x/sales/people", "/x/sales/companies/01JABC"} {
		if code, _, body := h.do("GET", p, hd, nil); code != http.StatusOK || !strings.Contains(body, "<title>sales</title>") {
			t.Errorf("%s: %d %q — every screen is the app", p, code, body)
		}
	}
	if code, _, body := h.do("GET", "/x/sales/assets/app-1.js", hd, nil); code != http.StatusOK || !strings.Contains(body, "console.log") {
		t.Errorf("asset: %d %q", code, body)
	}
	if code, _, _ := h.do("GET", "/x/sales/assets/missing.js", hd, nil); code != http.StatusNotFound {
		t.Errorf("a missing asset is a 404, not the page: %d", code)
	}
	if code, _, loc := h.do("GET", "/x/sales", hd, nil); code != http.StatusFound || loc != "/x/sales/" {
		t.Errorf("/x/sales: %d %s", code, loc)
	}
}

func TestDevLoginGrantsItsLoginEverything(t *testing.T) {
	h := newHarness(t, "tym83")
	if code, out, _ := h.do("GET", "/api/x/sales/access", nil, nil); code != http.StatusOK || out["read"] != true || out["write"] != true {
		t.Fatalf("dev access: %d %v", code, out)
	}
	if code, out, _ := h.do("POST", "/api/x/sales/companies", nil, map[string]any{"name": "Acme"}); code != http.StatusCreated || out["created_by"] != "tym83" {
		t.Fatalf("dev write: %d %v", code, out)
	}
	if h.forge.count() != 0 {
		t.Fatal("a dev login asks no forge")
	}
}

func TestIsLoopback(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:8790": true, "127.0.0.2:1": true, "localhost:8790": true, "[::1]:8790": true,
		":8790": false, "0.0.0.0:8790": false, "[::]:8790": false, "192.168.1.2:8790": false, "example.com:80": false,
	} {
		if got := server.IsLoopback(addr); got != want {
			t.Errorf("%s: %v", addr, got)
		}
	}
}
