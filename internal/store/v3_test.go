package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/aenix-io/aeman-sales/internal/salestest"
	"github.com/aenix-io/aeman-sales/internal/store"
	model "github.com/aenix-io/aeman-sales/pkg/sales"
)

// The v3 records go to their files and read back in another clone;
// a template is Markdown with front matter.
func TestV3RecordsRoundTrip(t *testing.T) {
	f := salestest.New(t)
	score := 81.0
	ch := store.Change{
		Playbooks: []model.Playbook{{ID: "warm", Name: "Warm intro", Roles: []model.Role{model.RoleChampion},
			Steps: []model.Step{{ID: "intro", Send: "email", Template: "intro"}, {ID: "w", Wait: "5d"}},
			On:    model.Reactions{Signal: &model.Reaction{RelevanceAtLeast: 3, RestartAt: "intro"}}}},
		Templates: []model.Template{{ID: "intro", Subject: "Hi {{first_name}}", Body: "Hello {{first_name}},\n\n{{personal}}\n", ApprovedBy: "tim", ApprovedAt: "2026-12-01"}},
		Sequences: []model.Sequence{{CompanyID: "c1", Playbook: "warm", Status: model.SeqActive, Step: "intro",
			History: []model.SeqEvent{{At: "2026-12-01", Kind: "start"}}}},
		Drafts:    []model.Draft{{ID: "d1", CompanyID: "c1", PersonID: "p1", Step: "intro", Status: model.DraftWaiting, Subject: "Hi"}},
		Mailboxes: []model.Mailbox{{ID: "m1", Email: "tim@aenix.io", Provider: "gmail", Token: "v1:sealed", WarmupScore: &score}},
		Credits:   []model.Credit{{ID: "k1", At: "2026-12-01", Source: "apollo", Credits: 3}},
	}
	if err := f.Store.Apply("tim", "v3", ch); err != nil {
		t.Fatal(err)
	}
	if err := f.Store.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	d := salestest.OpenAt(t, f.Remote).Data()
	if len(d.Playbooks) != 1 || d.Playbooks[0].Steps[1].Wait != "5d" || d.Playbooks[0].On.Signal.RestartAt != "intro" {
		t.Fatalf("playbooks %+v", d.Playbooks)
	}
	if len(d.Templates) != 1 || d.Templates[0].Body != "Hello {{first_name}},\n\n{{personal}}\n" || !d.Templates[0].Approved() || d.Templates[0].ID != "intro" {
		t.Fatalf("templates %+v", d.Templates)
	}
	if len(d.Sequences) != 1 || d.Sequences[0].CompanyID != "c1" || len(d.Sequences[0].History) != 1 {
		t.Fatalf("sequences %+v", d.Sequences)
	}
	if len(d.Drafts) != 1 || len(d.Mailboxes) != 1 || *d.Mailboxes[0].WarmupScore != 81 || len(d.Credits) != 1 {
		t.Fatalf("drafts %+v mailboxes %+v credits %+v", d.Drafts, d.Mailboxes, d.Credits)
	}
	if err := f.Store.Apply("tim", "drop", store.Change{DeleteTemplates: []string{"intro"}, DeleteDrafts: []string{"d1"}, DeleteMailboxes: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	if d := f.Store.Data(); len(d.Templates)+len(d.Drafts)+len(d.Mailboxes) != 0 {
		t.Fatal("deletes")
	}
}

func TestTemplateFileFormat(t *testing.T) {
	f := salestest.New(t)
	if err := f.Store.Apply("tim", "t", store.Change{Templates: []model.Template{{ID: "x", Subject: "S", Body: "B"}}}); err != nil {
		t.Fatal(err)
	}
	raw, err := f.Store.File("templates/x.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw, "---\nsubject: S\n---\nB\n") {
		t.Fatalf("%q", raw)
	}
}
