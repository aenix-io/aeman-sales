package service_test

import (
	"testing"

	"github.com/aenix-io/aemarket/internal/salestest"
	"github.com/aenix-io/aemarket/internal/service"
	model "github.com/aenix-io/aemarket/pkg/sales"
)

func TestSignalsLinkThePersonByName(t *testing.T) {
	f := salestest.New(t)
	co := salestest.Must[model.Company](t)(f.Svc.CreateCompany("tim", service.CompanyInput{Name: salestest.Str("Acme")}))
	anna := salestest.Must[model.Person](t)(f.Svc.CreatePerson("tim", service.PersonInput{Name: salestest.Str("Anna Müller"), CompanyID: &co.ID}))
	sci := salestest.Must[model.Person](t)(f.Svc.CreatePerson("tim", service.PersonInput{Name: salestest.Str("Sara Lee"), Segment: salestest.Str("science")}))
	res := salestest.Must[service.SignalResult](t)(f.Svc.AddSignals("tim", "agent", []service.SignalInput{
		{CompanyID: co.ID, PersonName: "ANNA MULLER", Category: "appearance", Title: "A talk", URL: "https://t/1"},
		{CompanyID: co.ID, PersonName: "Someone Else", Category: "appearance", Title: "Another talk", URL: "https://t/2"},
		{PersonName: "sara lee", Category: "post", Title: "A post", URL: "https://t/3"},
	}))
	if len(res.Added) != 3 {
		t.Fatalf("added %+v", res)
	}
	if a := res.Added[0]; a.PersonID != anna.ID || a.PersonName != "" {
		t.Fatalf("linked to Anna: %+v", a)
	}
	if b := res.Added[1]; b.PersonID != "" || b.PersonName != "Someone Else" {
		t.Fatalf("an unknown name stays text: %+v", b)
	}
	if c := res.Added[2]; c.PersonID != sci.ID || c.CompanyID != "" {
		t.Fatalf("a person-centred person without a company: %+v", c)
	}

	x := salestest.Must[model.Signal](t)(f.Svc.LinkSignalPerson("tim", res.Added[1].ID, anna.ID))
	if x.PersonID != anna.ID || x.PersonName != "" {
		t.Fatalf("linked by hand: %+v", x)
	}
	if _, err := f.Svc.LinkSignalPerson("tim", res.Added[1].ID, "nobody"); err == nil {
		t.Fatal("an unknown person is refused")
	}
}

func TestTenders(t *testing.T) {
	f := salestest.New(t)
	tender := service.SignalInput{Category: "tender", Title: "Sovereign cloud platform", URL: "https://simap.ch/1", Buyer: "Bundesamt für Informatik",
		Platform: "simap.ch", NoticeID: "123", Deadline: "2026-12-10", Value: "CHF 4M", Lots: "2 lots", Relevance: 1}
	res := salestest.Must[service.SignalResult](t)(f.Svc.AddSignals("tim", "agent", []service.SignalInput{tender}))
	if len(res.Added) != 1 {
		t.Fatalf("a tender with a buyer needs no company: %+v", res)
	}
	x := res.Added[0]
	if x.CompanyID != "" || x.Deadline != "2026-12-10" || x.Value != "CHF 4M" || x.Lots != "2 lots" || x.NoticeID != "123" {
		t.Fatalf("tender %+v", x)
	}
	again := tender
	again.URL = "https://simap.ch/other"
	if res := salestest.Must[service.SignalResult](t)(f.Svc.AddSignals("tim", "agent", []service.SignalInput{again})); len(res.Added) != 0 {
		t.Fatal("the same notice on the same platform is a duplicate")
	}
	bad := tender
	bad.NoticeID, bad.Deadline = "124", "soon"
	if res := salestest.Must[service.SignalResult](t)(f.Svc.AddSignals("tim", "agent", []service.SignalInput{bad})); len(res.Added) != 0 {
		t.Fatal("a deadline is a day")
	}
	if v := f.Svc.View(); v.Signals[0].Urgency != model.UrgencyNow {
		t.Fatalf("closing in nine days: act now: %+v", v.Signals[0])
	}

	added := salestest.Must[service.TenderBuyerResult](t)(f.Svc.AddTenderBuyer("tim", x.ID))
	c := added.Company
	if !added.Created || c.Name != "Bundesamt für Informatik" || c.Segment != model.SegmentDream100 || c.Tier != 2 || c.Country != "Switzerland" {
		t.Fatalf("buyer company %+v", c)
	}
	if added.Signal.CompanyID != c.ID {
		t.Fatalf("the tender is linked: %+v", added.Signal)
	}
	if _, err := f.Svc.AddTenderBuyer("tim", x.ID); err == nil {
		t.Fatal("a tender already about a company is refused")
	}

	other := tender
	other.NoticeID, other.URL = "125", "https://simap.ch/2"
	y := salestest.Must[service.SignalResult](t)(f.Svc.AddSignals("tim", "agent", []service.SignalInput{other})).Added[0]
	again2 := salestest.Must[service.TenderBuyerResult](t)(f.Svc.AddTenderBuyer("tim", y.ID))
	if again2.Created || again2.Company.ID != c.ID {
		t.Fatalf("a buyer already on record is linked, not duplicated: %+v", again2)
	}
	if res := salestest.Must[service.SignalResult](t)(f.Svc.AddSignals("tim", "agent", []service.SignalInput{{Category: "news", Title: "Orphan"}})); len(res.Skipped) != 1 {
		t.Fatalf("a signal without a company, a person or a buyer is refused: %+v", res)
	}
}

func TestEventsOfOthers(t *testing.T) {
	f := salestest.New(t)
	co := salestest.Must[model.Company](t)(f.Svc.CreateCompany("tim", service.CompanyInput{Name: salestest.Str("Acme")}))
	p := salestest.Must[model.Person](t)(f.Svc.CreatePerson("tim", service.PersonInput{Name: salestest.Str("Anna"), CompanyID: &co.ID}))
	if _, err := f.Svc.CreateEvent("tim", service.EventInput{Name: "X", Date: "2027-01-01", Kind: "party"}); err == nil {
		t.Fatal("an unknown kind is refused")
	}
	if _, err := f.Svc.CreateEvent("tim", service.EventInput{Name: "X", Date: "2027-01-01", CompanyIDs: []string{"nobody"}}); err == nil {
		t.Fatal("an unknown company is refused")
	}
	ours := salestest.Must[model.Event](t)(f.Svc.CreateEvent("tim", service.EventInput{Name: "Our webinar", Date: "2026-12-20", Kind: "ours"}))
	if ours.Kind != "" {
		t.Fatalf("ours is stored as the default: %+v", ours)
	}
	kc := salestest.Must[model.Event](t)(f.Svc.CreateEvent("tim", service.EventInput{Name: "KubeCon EU", Date: "2027-03-23", EndDate: "2027-03-26",
		Kind: "conference", Role: "considering", Region: "eu", CFPDeadline: "2026-12-15", CFPURL: "https://cfp", Cost: "EUR 1,200",
		CompanyIDs: []string{co.ID}, PersonIDs: []string{p.ID}}))
	kc = salestest.Must[model.Event](t)(f.Svc.UpdateEvent("tim", kc.ID, service.EventPatch{Role: salestest.Str("speaking"), PersonIDs: &[]string{}}))
	if kc.Role != "speaking" || len(kc.PersonIDs) != 0 || len(kc.CompanyIDs) != 1 || kc.Cost != "EUR 1,200" {
		t.Fatalf("patched: the fields given change, the rest stay: %+v", kc)
	}
	if _, err := f.Svc.UpdateEvent("tim", kc.ID, service.EventPatch{Region: salestest.Str("mars")}); err == nil {
		t.Fatal("an unknown region is refused")
	}
	salestest.Must[model.Event](t)(f.Svc.CreateEvent("tim", service.EventInput{Name: "Past meetup", Date: "2026-10-01", Kind: "meetup", Region: "na"}))

	all := salestest.Must[[]model.Event](t)(f.Svc.Events(service.EventFilter{}))
	if len(all) != 3 || all[0].Name != "Past meetup" {
		t.Fatalf("all, the earliest first: %+v", all)
	}
	if got := salestest.Must[[]model.Event](t)(f.Svc.Events(service.EventFilter{From: "2026-12-01", Kind: "conference", Region: "eu"})); len(got) != 1 || got[0].ID != kc.ID {
		t.Fatalf("filtered: %+v", got)
	}
	if got := salestest.Must[[]model.Event](t)(f.Svc.Events(service.EventFilter{Kind: "ours"})); len(got) != 1 || got[0].ID != ours.ID {
		t.Fatalf("ours includes the events without a kind: %+v", got)
	}
	if v := f.Svc.View(); len(v.Actions[1].Items) != 1 || v.Actions[1].Items[0].EventID != kc.ID {
		t.Fatalf("the CFP closing in 14 days is an action: %+v", v.Actions[1])
	}
}

func TestIntegratorLinks(t *testing.T) {
	f := salestest.New(t)
	buyer := salestest.Must[model.Company](t)(f.Svc.CreateCompany("tim", service.CompanyInput{Name: salestest.Str("Acme")}))
	integ := salestest.Must[model.Company](t)(f.Svc.CreateCompany("tim", service.CompanyInput{Name: salestest.Str("Red Hat GmbH"), Segment: salestest.Str("integrator")}))
	res := salestest.Must[service.IntegratorLinksResult](t)(f.Svc.AddIntegratorLinks("tim", []service.IntegratorLinkInput{
		{CompanyID: buyer.ID, Name: "red hat", What: "OpenShift rollout 2024", URL: "https://case", At: "2024"},
		{CompanyID: buyer.ID, Name: "Local Partner", What: "Racks"},
		{CompanyID: buyer.ID, IntegratorCompanyID: integ.ID, What: "OpenShift rollout 2024"},
		{CompanyID: "nobody", Name: "X"},
		{CompanyID: buyer.ID},
		{CompanyID: buyer.ID, IntegratorCompanyID: buyer.ID},
	}))
	if len(res.Added) != 2 || len(res.Skipped) != 4 {
		t.Fatalf("result %+v", res)
	}
	v := f.Svc.View()
	for _, c := range v.Companies {
		switch c.ID {
		case buyer.ID:
			if len(c.Integrators) != 2 || c.Integrators[0].CompanyID != integ.ID || c.Integrators[0].Name != "Red Hat GmbH" || c.Integrators[1].CompanyID != "" {
				t.Fatalf("links %+v", c.Integrators)
			}
		case integ.ID:
			if len(c.Customers) != 1 || c.Customers[0].CompanyID != buyer.ID || c.Customers[0].What != "OpenShift rollout 2024" {
				t.Fatalf("customers %+v", c.Customers)
			}
		}
	}
	// The dossier edits the list as a whole.
	c := salestest.Must[model.Company](t)(f.Svc.UpdateCompany("tim", buyer.ID, service.CompanyInput{Integrators: &[]model.IntegratorLink{{Name: "Local Partner", What: "Racks"}}}))
	if len(c.Integrators) != 1 {
		t.Fatalf("replaced %+v", c.Integrators)
	}
	if _, err := f.Svc.UpdateCompany("tim", buyer.ID, service.CompanyInput{Integrators: &[]model.IntegratorLink{{CompanyID: "nobody"}}}); err == nil {
		t.Fatal("an unknown integrator is refused")
	}
}

func TestFeedbackQuote(t *testing.T) {
	f := salestest.New(t)
	long := make([]rune, 400)
	for i := range long {
		long[i] = 'q'
	}
	fb := salestest.Must[model.Feedback](t)(f.Svc.CreateFeedback("tim", service.FeedbackInput{Element: "signals.feed > li.sales-feed-item:nth-of-type(2)", Route: "/signals",
		Quote: string(long), Text: "Too long"}))
	if len([]rune(fb.Quote)) != 300 {
		t.Fatalf("the quote is cut at 300: %d", len(fb.Quote))
	}
	list := salestest.Must[[]model.Feedback](t)(f.Svc.FeedbackList(""))
	if list[0].Quote != fb.Quote {
		t.Fatal("the quote is kept")
	}
}
