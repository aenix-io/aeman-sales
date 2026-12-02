package mcptools_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aenix-io/aeman-sales/internal/mcptools"
	"github.com/aenix-io/aeman-sales/internal/salestest"
	"github.com/aenix-io/aeman-sales/internal/service"
	model "github.com/aenix-io/aeman-sales/pkg/sales"
)

func connectMCP(t *testing.T, f *salestest.Fixture, v service.Visitor) *mcp.ClientSession {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "aeman", Version: "test"}, nil)
	mcptools.AddTools(srv, f.Svc, func(context.Context) (service.Visitor, error) { return v, nil })
	t1, t2 := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(context.Background(), t1, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil).Connect(context.Background(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func callTool(t *testing.T, cs *mcp.ClientSession, name string, args any) (map[string]any, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var out map[string]any
	if res.StructuredContent != nil {
		b, _ := json.Marshal(res.StructuredContent)
		_ = json.Unmarshal(b, &out)
	}
	return out, res.IsError
}

func TestMCPResearchLoop(t *testing.T) {
	f := salestest.New(t)
	co := salestest.Must[model.Company](t)(f.Svc.CreateCompany("tim", service.CompanyInput{Name: salestest.Str("Acme"), Domain: salestest.Str("acme.com")}))
	cs := connectMCP(t, f, service.Visitor{Login: "tim", CanRead: true, CanWrite: true})

	batch, isErr := callTool(t, cs, "sales_research_batch", map[string]any{})
	if isErr || batch["remaining"].(float64) != 1 || !strings.Contains(batch["rules"].(string), "sales_mark_researched") {
		t.Fatalf("batch: %v", batch)
	}
	added, _ := callTool(t, cs, "sales_add_signals", map[string]any{"signals": []map[string]any{
		{"company_id": co.ID, "category": "hiring", "title": "Hiring three SREs", "url": "https://jobs/1", "relevance": 2},
	}})
	if added["added"].(float64) != 1 {
		t.Fatalf("added: %v", added)
	}
	callTool(t, cs, "sales_mark_researched", map[string]any{"companies": []map[string]any{{"company_id": co.ID, "note": "hiring SREs"}}})
	batch, _ = callTool(t, cs, "sales_research_batch", map[string]any{})
	if batch["remaining"].(float64) != 0 {
		t.Fatalf("a researched company leaves today's research: %v", batch)
	}
	today, _ := callTool(t, cs, "sales_today", map[string]any{})
	if len(today["batch"].([]any)) != 1 {
		t.Fatalf("but stays in today's batch, passed: %v", today)
	}

	ro := connectMCP(t, f, service.Visitor{Login: "ro", CanRead: true})
	if _, isErr := callTool(t, ro, "sales_log_touch", map[string]any{"kind": "like", "company_id": co.ID}); !isErr {
		t.Fatal("a reader's write tool call must fail")
	}
}
