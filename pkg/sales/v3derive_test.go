package sales

import (
	"strings"
	"testing"
)

func v3Dataset() Dataset {
	yes := true
	return Dataset{
		Settings:  DefaultSettings(),
		Companies: []Company{{ID: "c1", Name: "Acme", Segment: SegmentDream100}, {ID: "c2", Name: "Beta", Segment: SegmentDream100}},
		People: []Person{
			{ID: "p1", Name: "Ann Berg", CompanyID: "c1", Role: RoleChampion, Email: "ann@acme.com", LinkedIn: "https://linkedin.com/in/ann"},
			{ID: "p2", Name: "Bob Ito", CompanyID: "c1", Role: RoleTechnical, Email: "bob@acme.com"},
			{ID: "p3", Name: "Cid Ray", CompanyID: "c2", Role: RoleChampion, Email: "cid@beta.com"},
		},
		Playbooks: []Playbook{{ID: "warm", Name: "Warm intro", AppliesTo: AppliesTo{Segment: SegmentDream100},
			Roles: []Role{RoleChampion, RoleTechnical},
			Steps: []Step{
				{ID: "intro", Send: StepEmail, Template: "intro"},
				{ID: "wait1", Wait: "3d"},
				{ID: "li", Send: StepLinkedInTask, Task: "Comment on their latest post", Touch: TouchCommentPost},
				{ID: "switch", Switch: "next_role", When: &Condition{Any: []Condition{{NoReplyAfter: "5d"}, {Bounced: &yes}}}},
			}}},
		Templates: []Template{{ID: "intro", Subject: "{{company}} and Cozystack", Body: "Hi {{first_name}}", ApprovedBy: "tim", ApprovedAt: "2026-11-30"}},
	}
}

func TestDeriveSequencesAndActions(t *testing.T) {
	d := v3Dataset()
	d.Sequences = []Sequence{{CompanyID: "c1", Playbook: "warm", PersonID: "p1", Step: "intro", StepSince: day, Status: SeqActive, StartedAt: day, RoundSince: day}}
	d.Drafts = []Draft{{ID: "d1", CompanyID: "c1", PersonID: "p1", Playbook: "warm", Step: "intro", Status: DraftWaiting, Subject: "Acme and Cozystack", To: "ann@acme.com", CreatedAt: day}}
	v := Derive(d, day)
	if len(v.Sequences) != 1 || v.Sequences[0].DraftID != "d1" || v.Sequences[0].StepLabel != "Email: intro" || !strings.Contains(v.Sequences[0].Waiting, "waits for approval") {
		t.Fatalf("%+v", v.Sequences)
	}
	var acme CompanyView
	for _, c := range v.Companies {
		if c.ID == "c1" {
			acme = c
		}
	}
	if acme.Sequence == nil || acme.Sequence.Playbook != "Warm intro" || acme.Sequence.PersonID != "p1" {
		t.Fatalf("a company in a sequence carries its step: %+v", acme.Sequence)
	}
	items := group(t, v, ActionApprove)
	if len(items) != 1 || items[0].DraftID != "d1" || !strings.Contains(items[0].Reasons[0], "Acme and Cozystack") {
		t.Fatalf("a waiting draft is an approve row: %+v", items)
	}

	d.Drafts[0].Status, d.Drafts[0].SentAt = DraftSent, day
	d.Sequences[0].Step, d.Sequences[0].StepSince = "li", day
	v = Derive(d, day)
	if len(group(t, v, ActionApprove)) != 0 {
		t.Fatal("a sent draft leaves the queue")
	}
	tasks := group(t, v, ActionTask)
	if len(tasks) != 1 || tasks[0].PersonID != "p1" || tasks[0].Touch != TouchCommentPost || tasks[0].Sequence != "c1" || tasks[0].Reasons[0] != "Comment on their latest post" {
		t.Fatalf("a LinkedIn step is a task row: %+v", tasks)
	}
	if v.Sequences[0].Task == "" {
		t.Fatal("the sequence view names the task")
	}
}

func TestDeriveMailboxesAndCredits(t *testing.T) {
	d := v3Dataset()
	d.Mailboxes = []Mailbox{{ID: "m1", Email: "tim@aenix.io", Token: "v1:x", ConnectedAt: "2026-11-20"}, {ID: "m2", Email: "b@aenix.io", Paused: true, ConnectedAt: day}}
	d.Drafts = []Draft{{ID: "d1", Status: DraftSent, MailboxID: "m1", SentAt: day + "T09:00:00Z", CreatedAt: day}}
	d.Credits = []Credit{{At: day, Credits: 120}}
	v := Derive(d, day)
	if v.Mailboxes[0].SentToday != 1 || v.Mailboxes[0].CapToday != 38 || !v.Mailboxes[0].Ready || !v.Mailboxes[0].Connected {
		t.Fatalf("%+v", v.Mailboxes[0])
	}
	if v.Mailboxes[1].Ready || !strings.Contains(v.Mailboxes[1].NotReady, "paused") {
		t.Fatalf("%+v", v.Mailboxes[1])
	}
	if v.Credits != (CreditsView{Budget: 500, Spent: 120, Left: 380}) {
		t.Fatalf("%+v", v.Credits)
	}
}

func TestPlanWeek(t *testing.T) {
	d := v3Dataset()
	plan := PlanWeek(d, day, 7)
	var lines []string
	for _, p := range plan {
		lines = append(lines, p.Date+" "+p.CompanyID+" "+p.Kind+" "+p.Text)
	}
	text := strings.Join(lines, "\n")
	for _, want := range []string{
		day + " c1 start started with Ann Berg (champion)",
		day + " c1 email Acme and Cozystack → Ann Berg",
		day + " c2 email Beta and Cozystack → Cid Ray",
		"2026-12-04 c1 task a LinkedIn task for Ann Berg",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the plan says %q:\n%s", want, text)
		}
	}
	if strings.Count(text, "c1 task") != 1 {
		t.Fatalf("an open task is listed once, the day it opens:\n%s", text)
	}
}

func TestPlanWeekApprovesTheWaitingDraftsToday(t *testing.T) {
	d := v3Dataset()
	d.Sequences = []Sequence{{CompanyID: "c1", Playbook: "warm", PersonID: "p1", Step: "intro", StepSince: day, Status: SeqActive, StartedAt: day, RoundSince: day}}
	d.Drafts = []Draft{{ID: "d1", CompanyID: "c1", PersonID: "p1", Step: "intro", Status: DraftWaiting, Subject: "Acme and Cozystack"}}
	var text []string
	for _, p := range PlanWeek(d, day, 7) {
		if p.CompanyID == "c1" {
			text = append(text, p.Date+" "+p.Kind+" "+p.Text)
		}
	}
	got := strings.Join(text, "\n")
	if !strings.Contains(got, day+" email Acme and Cozystack → Ann Berg") || !strings.Contains(got, "2026-12-04 task") {
		t.Fatalf("a waiting draft counts as sent today and the steps after it follow:\n%s", got)
	}
}
