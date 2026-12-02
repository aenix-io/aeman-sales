package mcptools_test

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aenix-io/aemarket/internal/salestest"
	"github.com/aenix-io/aemarket/internal/service"
	model "github.com/aenix-io/aemarket/pkg/sales"
)

func TestMCPEnrichmentAndSequences(t *testing.T) {
	f := salestest.New(t)
	f.V3(t)
	co := salestest.Must[model.Company](t)(f.Svc.CreateCompany("tim", service.CompanyInput{Name: salestest.Str("Acme"), Domain: salestest.Str("acme.com")}))
	cs := connectMCP(t, f, service.Visitor{Login: "tim", CanRead: true, CanWrite: true, CanAdmin: true})

	caps, _ := callTool(t, cs, "sales_connectors", map[string]any{})
	if caps["linkedin"] != "manual" || len(caps["enrichers"].([]any)) != 2 {
		t.Fatalf("%v", caps)
	}
	dry, isErr := callTool(t, cs, "sales_enrich_company", map[string]any{"company_id": co.ID, "dry_run": true})
	if isErr || dry["credits"].(float64) != 1 || dry["dry_run"] != true {
		t.Fatalf("%v", dry)
	}
	found, _ := callTool(t, cs, "sales_find_people", map[string]any{"company_id": co.ID, "titles": []string{"VP"}})
	if len(found["candidates"].([]any)) != 3 || found["enrich_cost"].(float64) != 3 {
		t.Fatalf("%v", found)
	}
	if len(f.Store.Data().People) != 0 {
		t.Fatal("find writes nothing")
	}

	p := salestest.Must[model.Person](t)(f.Svc.CreatePerson("tim", service.PersonInput{Name: salestest.Str("Ann Berg"), CompanyID: salestest.Str(co.ID),
		Role: salestest.Str("champion"), Email: salestest.Str("ann@acme.com")}))
	_, _ = f.Svc.SaveTemplate("tim", "intro", service.TemplateInput{Subject: "Hi", Body: "Hi {{first_name}}\n{{personal}}"})
	if _, err := f.Svc.SavePlaybook("tim", "warm", "name: Warm\napplies_to: {segment: dream100}\nsteps:\n  - id: intro\n    send: email\n    template: intro\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Svc.Tick(ctx()); err != nil {
		t.Fatal(err)
	}
	drafts, _ := callTool(t, cs, "sales_drafts", map[string]any{})
	list := drafts["drafts"].([]any)
	if len(list) != 1 {
		t.Fatalf("%v", drafts)
	}
	id := list[0].(map[string]any)["id"].(string)
	out, isErr := callTool(t, cs, "sales_draft_propose", map[string]any{"draft_id": id, "personal": "Your KubeCon talk on VMs was great."})
	if isErr || out["personal"] != "Your KubeCon talk on VMs was great." || out["status"] != "waiting" {
		t.Fatalf("Claude writes the paragraph; the draft still waits: %v", out)
	}
	seqs, _ := callTool(t, cs, "sales_sequences", map[string]any{})
	s := seqs["sequences"].([]any)[0].(map[string]any)
	if s["company"] != "Acme" || s["person_id"] != p.ID || !strings.Contains(s["waiting"].(string), "approval") {
		t.Fatalf("%v", s)
	}
	if _, isErr := callTool(t, cs, "sales_sequence_pause", map[string]any{"company_id": co.ID, "reason": "holidays"}); isErr {
		t.Fatal("pause")
	}
	if _, isErr := callTool(t, cs, "sales_sequence_resume", map[string]any{"company_id": co.ID}); isErr {
		t.Fatal("resume")
	}
	if _, isErr := callTool(t, cs, "sales_sequence_switch", map[string]any{"company_id": co.ID, "reason": "x"}); !isErr {
		t.Fatal("nobody else to switch to")
	}
	if plan, isErr := callTool(t, cs, "sales_sequence_plan", map[string]any{"days": 3}); isErr || plan["plan"] == nil {
		t.Fatalf("%v", plan)
	}
	for _, name := range []string{"sales_draft_approve", "sales_send", "sales_approve"} {
		if res, err := cs.CallTool(ctx(), mcpParams(name)); err == nil && !res.IsError {
			t.Fatalf("no tool approves or sends: %s answered", name)
		}
	}
}

func ctx() context.Context { return context.Background() }

func mcpParams(name string) *mcp.CallToolParams {
	return &mcp.CallToolParams{Name: name, Arguments: map[string]any{}}
}
