package api_test

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/aenix-io/aeman-sales/internal/salestest"
	"github.com/aenix-io/aeman-sales/internal/service"
)

func TestV3OverHTTP(t *testing.T) {
	f := salestest.New(t)
	srv := serve(t, f, service.Visitor{Login: "tim", CanRead: true, CanWrite: true})
	_, st := call(t, srv, "GET", "/api/x/sales/state", nil)
	for _, k := range []string{"sequences", "drafts", "mailboxes", "playbooks", "templates"} {
		if st[k] == nil {
			t.Fatalf("%s comes as [], never null", k)
		}
	}
	if c := st["connectors"].(map[string]any); c["linkedin"] != "manual" || c["mail"].(map[string]any)["can_connect"] != false {
		t.Fatalf("capabilities without connectors: %v", c)
	}
	code, out := call(t, srv, "POST", "/api/x/sales/mailboxes/connect", map[string]any{"email": "tim@aenix.io"})
	if code != http.StatusPreconditionFailed || out["code"] != "mailNotConfigured" {
		t.Fatalf("a missing connector is refused with its reason: %d %v", code, out)
	}

	f.V3(t)
	code, out = call(t, srv, "POST", "/api/x/sales/mailboxes/connect", map[string]any{"email": "tim@aenix.io"})
	if code != http.StatusOK {
		t.Fatalf("%d %v", code, out)
	}
	u, _ := url.Parse(out["url"].(string))
	if !strings.HasPrefix(u.String(), srv.URL+"/api/x/sales/mailboxes/callback?") {
		t.Fatalf("the return address is this server's callback: %s", u)
	}
	resp, err := http.Get(u.String())
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.Contains(string(page), `"ok":true`) || !strings.Contains(string(page), "Connected tim@aenix.io") {
		t.Fatalf("the callback page tells the opener: %s", page)
	}
	resp, _ = http.Get(srv.URL + "/api/x/sales/mailboxes/callback?state=forged&code=fake:x@y.z")
	page, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.Contains(string(page), `"ok":false`) || strings.Contains(string(page), "<script>alert") {
		t.Fatalf("a forged state is refused: %s", page)
	}

	raw, _ := http.Get(srv.URL + "/api/x/sales/state")
	body, _ := io.ReadAll(raw.Body)
	_ = raw.Body.Close()
	if strings.Contains(string(body), "fake-refresh") || strings.Contains(string(body), `"token"`) || strings.Contains(string(body), "v1:") {
		t.Fatal("no token, sealed or not, ever leaves in a response")
	}

	code, chk := call(t, srv, "POST", "/api/x/sales/playbooks/check", map[string]any{"id": "x", "yaml": "name: X\nsteps:\n  - id: w\n    wait: 2d\n"})
	if code != http.StatusOK || chk["problem"] != nil || chk["playbook"] == nil {
		t.Fatalf("%d %v", code, chk)
	}
	code, out = call(t, srv, "PUT", "/api/x/sales/playbooks/x", map[string]any{"yaml": "name: X\nsteps: []\n"})
	if code != http.StatusBadRequest || !strings.Contains(out["detail"].(string), "at least one step") {
		t.Fatalf("an unsound playbook is not stored: %d %v", code, out)
	}

	reader := serve(t, f, service.Visitor{Login: "ro", CanRead: true})
	if code, _ := call(t, reader, "POST", "/api/x/sales/drafts/x/approve", map[string]any{}); code != http.StatusForbidden {
		t.Fatalf("a reader approves nothing: %d", code)
	}
	if code, _ := call(t, reader, "GET", "/api/x/sales/sequences/plan", nil); code != http.StatusOK {
		t.Fatalf("but reads the plan: %d", code)
	}
}
