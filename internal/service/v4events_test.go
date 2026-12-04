package service_test

import (
	"testing"

	"github.com/aenix-io/aemarket/internal/salestest"
	"github.com/aenix-io/aemarket/internal/service"
	model "github.com/aenix-io/aemarket/pkg/sales"
)

func TestPresencesAtEvents(t *testing.T) {
	f := salestest.New(t)
	acme := salestest.Must[model.Company](t)(f.Svc.CreateCompany("tim", service.CompanyInput{Name: salestest.Str("Acme"), Domain: salestest.Str("acme.io")}))
	beta := salestest.Must[model.Company](t)(f.Svc.CreateCompany("tim", service.CompanyInput{Name: salestest.Str("Beta Cloud")}))
	anna := salestest.Must[model.Person](t)(f.Svc.CreatePerson("tim", service.PersonInput{Name: salestest.Str("Anna Müller"), CompanyID: &acme.ID}))
	salestest.Must[model.Person](t)(f.Svc.CreatePerson("tim", service.PersonInput{Name: salestest.Str("Anna Muller"), CompanyID: &beta.ID}))
	bob := salestest.Must[model.Person](t)(f.Svc.CreatePerson("tim", service.PersonInput{Name: salestest.Str("Bob Stone"), CompanyID: &beta.ID}))
	ev := salestest.Must[model.Event](t)(f.Svc.CreateEvent("tim", service.EventInput{Name: "KubeCon EU", Date: "2026-12-20", Kind: "conference", URL: "https://kubecon"}))
	far := salestest.Must[model.Event](t)(f.Svc.CreateEvent("tim", service.EventInput{Name: "Far Expo", Date: "2027-02-15", Kind: "exhibition"}))

	names := []service.AttendeeName{
		{Name: "ANNA MULLER", Company: "acme.io", Role: "Keynote", Presence: "speaking"},
		{Name: "Bob Stone"},
		{Name: "Anna Muller"},
		{Name: "Nobody Here"},
	}
	companies := []service.AttendeeCompany{{Name: "Beta Cloud", Presence: "sponsoring"}, {Name: "acme.io", Presence: "exhibiting"}, {Name: "Gamma"}}
	res := salestest.Must[service.AttendeesResult](t)(f.Svc.MatchEventAttendees("tim", "agent", ev.ID, names, companies))
	if len(res.Matched) != 4 || len(res.Unmatched) != 3 {
		t.Fatalf("result %+v", res)
	}
	if m := res.Matched[0]; m.PersonID != anna.ID || m.Presence != "speaking" || !m.New {
		t.Fatalf("Anna at Acme, preferred over her namesake: %+v", m)
	}
	if m := res.Matched[1]; m.PersonID != bob.ID || m.Presence != "attending" {
		t.Fatalf("Bob attends by default: %+v", m)
	}
	again := salestest.Must[service.AttendeesResult](t)(f.Svc.MatchEventAttendees("tim", "agent", ev.ID, names, companies))
	for _, m := range again.Matched {
		if m.New {
			t.Fatalf("idempotent: %+v", again)
		}
	}
	v := f.Svc.View()
	if len(v.Signals) != 4 {
		t.Fatalf("one signal per presence: %d", len(v.Signals))
	}
	for _, s := range v.Signals {
		// In 19 days Anna's talk is act now, every other presence worth a touch.
		want := model.UrgencyTouch
		if s.PersonID == anna.ID {
			want = model.UrgencyNow
		}
		if s.Category != model.SignalEvent || s.EventID != ev.ID || s.Urgency != want || s.EventDays == nil || *s.EventDays != 19 {
			t.Fatalf("an event in 19 days: %+v", s)
		}
		if s.PersonID == anna.ID && (s.Title != "Speaking at KubeCon EU" || s.Summary != "Keynote" || s.URL != "https://kubecon") {
			t.Fatalf("Anna's signal: %+v", s)
		}
	}

	res2 := salestest.Must[service.SignalResult](t)(f.Svc.AddSignals("tim", "agent", []service.SignalInput{
		{CompanyID: acme.ID, EventID: far.ID, Presence: "exhibiting", Category: "news"},
		{CompanyID: acme.ID, EventID: far.ID, Presence: "dancing"},
		{CompanyID: acme.ID, Presence: "speaking", Category: "news", Title: "x"},
		{CompanyID: acme.ID, EventID: "nope"},
	}))
	if len(res2.Added) != 1 || len(res2.Skipped) != 3 || res2.Added[0].Category != model.SignalEvent || res2.Added[0].Title != "Exhibiting at Far Expo" {
		t.Fatalf("add with an event: %+v", res2)
	}
	for _, s := range f.Svc.View().Signals {
		if s.EventID == far.ID && s.Urgency != model.UrgencyBackground {
			t.Fatalf("a booth at an event in 76 days is background: %+v", s)
		}
	}
	if _, err := f.Svc.MatchEventAttendees("tim", "agent", "nope", nil, nil); err == nil {
		t.Fatal("an unknown event is refused")
	}
}
