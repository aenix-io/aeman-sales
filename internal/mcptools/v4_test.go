package mcptools_test

import (
	"strings"
	"testing"

	"github.com/aenix-io/aemarket/internal/salestest"
	"github.com/aenix-io/aemarket/internal/service"
	model "github.com/aenix-io/aemarket/pkg/sales"
)

func TestMCPTendersEventsAndIntegrators(t *testing.T) {
	f := salestest.New(t)
	co := salestest.Must[model.Company](t)(f.Svc.CreateCompany("tim", service.CompanyInput{Name: salestest.Str("Acme")}))
	integ := salestest.Must[model.Company](t)(f.Svc.CreateCompany("tim", service.CompanyInput{Name: salestest.Str("Integra"), Segment: salestest.Str("integrator")}))
	anna := salestest.Must[model.Person](t)(f.Svc.CreatePerson("tim", service.PersonInput{Name: salestest.Str("Anna Novák"), CompanyID: &co.ID}))
	cs := connectMCP(t, f, service.Visitor{Login: "tim", CanRead: true, CanWrite: true})

	batch, _ := callTool(t, cs, "sales_research_batch", map[string]any{})
	if !strings.Contains(batch["tenders"].(string), "SAM.gov") {
		t.Fatalf("the batch tells where to look for tenders: %v", batch["tenders"])
	}
	added, isErr := callTool(t, cs, "sales_add_signals", map[string]any{"signals": []map[string]any{
		{"category": "tender", "title": "Private cloud", "buyer": "City of Lisbon", "platform": "TED", "notice_id": "2026/S 1", "deadline": "2026-12-12", "value": "EUR 2M", "url": "https://ted/1"},
		{"company_id": co.ID, "person_name": "anna novak", "category": "appearance", "title": "A talk", "url": "https://talk/1", "relevance": 2},
	}})
	if isErr || added["added"].(float64) != 2 {
		t.Fatalf("added: %v", added)
	}
	dossier, _ := callTool(t, cs, "sales_dossier", map[string]any{"person_id": anna.ID})
	if sigs := dossier["signals"].([]any); len(sigs) != 1 || sigs[0].(map[string]any)["urgency"].(float64) != 2 {
		t.Fatalf("the talk is linked to Anna, with its urgency: %v", dossier["signals"])
	}

	ev, isErr := callTool(t, cs, "sales_add_event", map[string]any{"name": "KubeCon EU", "date": "2027-03-23", "kind": "conference", "role": "considering",
		"region": "eu", "cfp_deadline": "2026-12-20", "company_ids": []string{co.ID}})
	if isErr || ev["kind"] != "conference" {
		t.Fatalf("event: %v", ev)
	}
	up, isErr := callTool(t, cs, "sales_update_event", map[string]any{"id": ev["id"], "role": "speaking", "person_ids": []string{anna.ID}})
	if isErr || up["role"] != "speaking" || up["region"] != "eu" || len(up["person_ids"].([]any)) != 1 {
		t.Fatalf("update: %v", up)
	}
	list, _ := callTool(t, cs, "sales_list_events", map[string]any{"from": "2026-12-01", "region": "eu"})
	if len(list["events"].([]any)) != 1 {
		t.Fatalf("list: %v", list)
	}
	if list, _ := callTool(t, cs, "sales_list_events", map[string]any{"kind": "ours"}); len(list["events"].([]any)) != 0 {
		t.Fatalf("no events of ours: %v", list)
	}
	if d, _ := callTool(t, cs, "sales_dossier", map[string]any{"company_id": co.ID}); len(d["events"].([]any)) != 1 {
		t.Fatalf("the company's events: %v", d["events"])
	}

	links, isErr := callTool(t, cs, "sales_add_integrator_links", map[string]any{"links": []map[string]any{
		{"company_id": co.ID, "name": "integra", "what": "VMware exit", "url": "https://case/1", "at": "2025"},
	}})
	if isErr || len(links["added"].([]any)) != 1 {
		t.Fatalf("links: %v", links)
	}
	if d, _ := callTool(t, cs, "sales_dossier", map[string]any{"company_id": integ.ID}); len(d["company"].(map[string]any)["customers"].([]any)) != 1 {
		t.Fatalf("the integrator's customers: %v", d["company"])
	}

	match := map[string]any{"event_id": ev["id"], "names": []map[string]any{{"name": "ANNA NOVAK", "presence": "speaking"}, {"name": "Stranger"}},
		"companies": []map[string]any{{"name": "Integra", "presence": "sponsoring"}}}
	m, isErr := callTool(t, cs, "sales_match_event_attendees", match)
	if isErr || len(m["matched"].([]any)) != 2 || len(m["unmatched"].([]any)) != 1 || m["matched"].([]any)[0].(map[string]any)["new"] != true {
		t.Fatalf("match: %v", m)
	}
	if m, _ := callTool(t, cs, "sales_match_event_attendees", match); m["matched"].([]any)[0].(map[string]any)["new"] != false {
		t.Fatalf("idempotent: %v", m)
	}

	reader := connectMCP(t, f, service.Visitor{Login: "ro", CanRead: true})
	if _, isErr := callTool(t, reader, "sales_update_event", map[string]any{"id": ev["id"], "role": "attending"}); !isErr {
		t.Fatal("a reader cannot edit events")
	}
}
