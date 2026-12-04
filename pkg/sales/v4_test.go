package sales

import (
	"reflect"
	"testing"
)

func TestUrgency(t *testing.T) {
	now := mustDayOf(day)
	cases := []struct {
		name string
		s    Signal
		want int
	}{
		{"no relevance is background", Signal{Category: SignalNews}, UrgencyBackground},
		{"relevance 2 is worth a touch", Signal{Category: SignalNews, Relevance: 2}, UrgencyTouch},
		{"relevance 3 is act now", Signal{Category: SignalNews, Relevance: 3}, UrgencyNow},
		{"a tender closing in 14 days is act now", Signal{Category: SignalTender, Relevance: 1, Deadline: "2026-12-15"}, UrgencyNow},
		{"a tender closing in 15 days keeps its relevance", Signal{Category: SignalTender, Relevance: 1, Deadline: "2026-12-16"}, UrgencyBackground},
		{"a closed tender keeps its relevance", Signal{Category: SignalTender, Relevance: 2, Deadline: "2026-11-30"}, UrgencyTouch},
		{"a deadline only counts for a tender", Signal{Category: SignalNews, Relevance: 1, Deadline: "2026-12-02"}, UrgencyBackground},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Urgency(tc.s, nil, now); got != tc.want {
				t.Fatalf("urgency %d, want %d", got, tc.want)
			}
		})
	}
}

func TestUrgencyOfAPresenceAtAnEvent(t *testing.T) {
	now := mustDayOf(day)
	talk := Signal{Category: SignalEvent, EventID: "e", Presence: PresenceSpeaking, PersonID: "p", Relevance: 3}
	named := Signal{Category: SignalEvent, EventID: "e", Presence: PresenceSpeaking, PersonName: "Anna Novak", Relevance: 3}
	booth := Signal{Category: SignalEvent, EventID: "e", Presence: PresenceExhibiting, Relevance: 3}
	slot := Signal{Category: SignalEvent, EventID: "e", Presence: PresenceSpeaking, Relevance: 3}
	visit := Signal{Category: SignalEvent, EventID: "e", Presence: PresenceAttending, PersonID: "p", Relevance: 3}
	sponsor := Signal{Category: SignalEvent, EventID: "e", Presence: PresenceSponsoring, Relevance: 1}
	cases := []struct {
		name string
		s    Signal
		e    *Event
		want int
	}{
		{"a talk in 30 days: act now", talk, &Event{Date: "2026-12-31"}, UrgencyNow},
		{"a talk by a named person in 30 days: act now", named, &Event{Date: "2026-12-31"}, UrgencyNow},
		{"a talk under way: act now", talk, &Event{Date: "2026-11-30", EndDate: "2026-12-02"}, UrgencyNow},
		{"a talk in 31 days: worth a touch", talk, &Event{Date: "2027-01-01"}, UrgencyTouch},
		{"a talk in 90 days: worth a touch", talk, &Event{Date: "2027-03-01"}, UrgencyTouch},
		{"a talk in 91 days: background", talk, &Event{Date: "2027-03-02"}, UrgencyBackground},
		{"a talk over: background", talk, &Event{Date: "2026-11-01"}, UrgencyBackground},
		{"a booth in 30 days: worth a touch", booth, &Event{Date: "2026-12-31"}, UrgencyTouch},
		{"a booth under way: worth a touch", booth, &Event{Date: "2026-11-30", EndDate: "2026-12-02"}, UrgencyTouch},
		{"a booth in 31 days: background", booth, &Event{Date: "2027-01-01"}, UrgencyBackground},
		{"a company's speaking slot in 10 days: worth a touch", slot, &Event{Date: "2026-12-11"}, UrgencyTouch},
		{"a person attending in 10 days: worth a touch", visit, &Event{Date: "2026-12-11"}, UrgencyTouch},
		{"a sponsorship in 10 days: worth a touch", sponsor, &Event{Date: "2026-12-11"}, UrgencyTouch},
		{"a sponsorship in 60 days: background", sponsor, &Event{Date: "2027-01-30"}, UrgencyBackground},
		{"unknown event: the stored relevance", booth, nil, UrgencyNow},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Urgency(tc.s, tc.e, now); got != tc.want {
				t.Fatalf("urgency %d, want %d", got, tc.want)
			}
		})
	}
	d := Dataset{Settings: DefaultSettings(), Companies: []Company{company("c")}, People: []Person{person("p", "c")}, Events: []Event{{ID: "e", Name: "Expo", Date: "2026-12-11"}},
		Signals: []Signal{
			{ID: "s", CompanyID: "c", Category: SignalEvent, EventID: "e", Presence: PresenceExhibiting, Title: "Exhibiting at Expo", At: "2026-10-01"},
			{ID: "t", CompanyID: "c", PersonID: "p", Category: SignalEvent, EventID: "e", Presence: PresenceSpeaking, Title: "Speaking at Expo", At: "2026-10-01"},
		}}
	v := Derive(d, day)
	if v.Signals[0].EventDays == nil || *v.Signals[0].EventDays != 10 || v.Signals[0].Urgency != UrgencyTouch {
		t.Fatalf("a booth at a near event is worth a touch: %+v", v.Signals[0])
	}
	if now := group(t, v, ActionActNow); len(now) != 1 || now[0].Signal.ID != "t" || now[0].PersonID != "p" {
		t.Fatalf("an old record of a talk at a near event is act now, the booth is not: %+v", now)
	}
}

func TestSignalViewsCarryUrgencyAndDaysLeft(t *testing.T) {
	d := Dataset{Settings: DefaultSettings(), Signals: []Signal{
		{ID: "t", Category: SignalTender, Buyer: "City of Lisbon", Deadline: "2026-12-06", Title: "Private cloud", At: "2026-11-20"},
		{ID: "n", CompanyID: "c", Category: SignalNews, Title: "News", At: "2026-11-30"},
	}}
	v := Derive(d, day)
	if v.Signals[0].Urgency != UrgencyNow || v.Signals[0].DaysLeft == nil || *v.Signals[0].DaysLeft != 5 {
		t.Fatalf("tender: %+v", v.Signals[0])
	}
	if v.Signals[1].Urgency != UrgencyBackground || v.Signals[1].DaysLeft != nil {
		t.Fatalf("news: %+v", v.Signals[1])
	}
}

func TestPersonNameKey(t *testing.T) {
	cases := map[string]string{
		"José  María-López": "jose maria lopez",
		"JÜRGEN Weiß":       "jurgen weiss",
		"Seán O'Brien":      "sean obrien",
		"  ":                "",
		"Łukasz Żółć":       "lukasz zolc",
	}
	for in, want := range cases {
		if got := PersonNameKey(in); got != want {
			t.Errorf("PersonNameKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMatchPerson(t *testing.T) {
	people := []Person{
		{ID: "a", Name: "Anna Müller", CompanyID: "c"},
		{ID: "b", Name: "Bob Smith", CompanyID: "c"},
		{ID: "b2", Name: "Bob Smith", CompanyID: "c"},
		{ID: "x", Name: "Anna Muller", CompanyID: "other"},
		{ID: "s", Name: "Sara Lee", Segment: SegmentScience},
		{ID: "o", Name: "Olga Kim"},
	}
	if p, ok := MatchPerson(people, "c", "anna muller"); !ok || p.ID != "a" {
		t.Fatalf("accent- and case-insensitive within the company: %v %v", p, ok)
	}
	if _, ok := MatchPerson(people, "c", "Bob Smith"); ok {
		t.Fatal("two matches link nobody")
	}
	if _, ok := MatchPerson(people, "c", "Anna"); ok {
		t.Fatal("the full name, not a part")
	}
	if p, ok := MatchPerson(people, "", "SARA LEE"); !ok || p.ID != "s" {
		t.Fatalf("without a company: the person-centred segments: %v %v", p, ok)
	}
	if _, ok := MatchPerson(people, "", "Olga Kim"); ok {
		t.Fatal("a person of no person-centred segment is not matched without a company")
	}
}

func TestCustomersOfIntegrators(t *testing.T) {
	integ := Company{ID: "i", Name: "Integrator", Segment: SegmentIntegrator}
	a := company("a")
	a.Integrators = []IntegratorLink{{CompanyID: "i", Name: "Integrator", What: "OpenShift rollout", At: "2024"}, {Name: "Untracked"}}
	b := company("b")
	b.Integrators = []IntegratorLink{{CompanyID: "i", Name: "Integrator", What: "VMware exit", At: "2025-03"}}
	v := Derive(Dataset{Settings: DefaultSettings(), Companies: []Company{integ, a, b}}, day)
	var got []Customer
	for _, c := range v.Companies {
		if c.ID == "i" {
			got = c.Customers
		} else if c.Customers != nil {
			t.Fatalf("%s has no customers: %+v", c.ID, c.Customers)
		}
	}
	want := []Customer{{CompanyID: "b", Name: "b", What: "VMware exit", At: "2025-03"}, {CompanyID: "a", Name: "a", What: "OpenShift rollout", At: "2024"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("customers %+v", got)
	}
}

func TestFindIntegrator(t *testing.T) {
	cs := []Company{{ID: "i", Name: "Red Hat GmbH", Segment: SegmentIntegrator}, {ID: "d", Name: "Acme", Segment: SegmentDream100}}
	if c, ok := FindIntegrator(cs, "red hat"); !ok || c.ID != "i" {
		t.Fatalf("by name, legal suffix aside: %v %v", c, ok)
	}
	if _, ok := FindIntegrator(cs, "Acme"); ok {
		t.Fatal("only integrators")
	}
}

func TestPlatformCountry(t *testing.T) {
	cases := map[string]string{"SAM.gov": "United States", "simap.ch": "Switzerland", "TED": "", "Find a Tender": "United Kingdom",
		"Abu Dhabi procurement portal": "United Arab Emirates", "": "", "somewhere": ""}
	for in, want := range cases {
		if got := PlatformCountry(in); got != want {
			t.Errorf("PlatformCountry(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestActNowAndCFPActions(t *testing.T) {
	parked := company("parked")
	parked.Parked = true
	d := Dataset{
		Settings:  DefaultSettings(),
		Companies: []Company{company("c"), parked},
		People:    []Person{person("p", "c")},
		Signals: []Signal{
			{ID: "old", CompanyID: "c", Category: SignalNews, Relevance: 3, Title: "Old news", At: "2026-11-01"},
			{ID: "new", CompanyID: "c", Category: SignalNews, Relevance: 3, Title: "New news", At: "2026-11-30"},
			{ID: "talk", CompanyID: "c", PersonID: "p", Category: SignalAppearance, Relevance: 3, Title: "A talk", At: "2026-11-25"},
			{ID: "mild", CompanyID: "c", Category: SignalNews, Relevance: 2, Title: "Mild", At: "2026-11-30"},
			{ID: "tender", Category: SignalTender, Buyer: "City", Deadline: "2026-12-10", Title: "Cloud tender", At: "2026-10-01", URL: "https://ted/1"},
			{ID: "hidden", CompanyID: "parked", Category: SignalNews, Relevance: 3, Title: "Parked", At: "2026-11-30"},
		},
		Events: []Event{
			{ID: "e1", Name: "KubeCon", Kind: EventConference, Date: "2027-03-20", CFPDeadline: "2026-12-20", CFPURL: "https://cfp"},
			{ID: "e2", Name: "Later", Kind: EventConference, Date: "2027-06-01", CFPDeadline: "2026-12-23"},
			{ID: "e3", Name: "Closed", Kind: EventConference, Date: "2027-01-01", CFPDeadline: "2026-11-30"},
		},
	}
	v := Derive(d, day)
	acts := group(t, v, ActionActNow)
	var ids []string
	for _, it := range acts {
		ids = append(ids, it.Signal.ID)
	}
	if !reflect.DeepEqual(ids, []string{"tender", "new", "talk"}) {
		t.Fatalf("act now: the closing tender first, then the newest: %v", ids)
	}
	if acts[0].CompanyID != "" || acts[0].URL != "https://ted/1" || acts[0].Reasons[1] != "Tender closes in 9 days" {
		t.Fatalf("tender row %+v", acts[0])
	}
	if acts[2].PersonID != "p" || acts[2].CompanyID != "c" {
		t.Fatalf("a person's signal is their row: %+v", acts[2])
	}
	if n := group(t, v, ActionNews); len(n) != 0 {
		t.Fatalf("news already among act now is not repeated: %+v", n)
	}
	cfp := group(t, v, ActionCFP)
	if len(cfp) != 1 || cfp[0].EventID != "e1" || cfp[0].Reasons[0] != "CFP closes in 19 days" || cfp[0].URL != "https://cfp" {
		t.Fatalf("cfp %+v", cfp)
	}
}

func TestOnlyVoicedEventsAreReasons(t *testing.T) {
	d := Dataset{
		Settings:  DefaultSettings(),
		Companies: []Company{company("c")},
		People:    []Person{person("p", "c")},
		Touches:   []Touch{touch("1", "p", "c", "connect_accepted", "2026-11-20")},
		Events: []Event{
			{ID: "ours", Name: "Our webinar", Date: "2026-12-10"},
			{ID: "talk", Name: "A conference", Kind: EventConference, Role: EventSpeaking, Date: "2026-12-12"},
			{ID: "visit", Name: "A fair", Kind: EventExhibition, Role: EventAttending, Date: "2026-12-14"},
		},
	}
	v := Derive(d, day)
	want := []string{"Upcoming: Our webinar on 2026-12-10", "Upcoming: A conference on 2026-12-12"}
	if !reflect.DeepEqual(v.People[0].OfferReasons, want) {
		t.Fatalf("reasons %v", v.People[0].OfferReasons)
	}
	if d.Events[1].Involves("x") || !(Event{PersonIDs: []string{"x"}}).Involves("x") || !(Event{CompanyIDs: []string{"c"}}).Involves("c") {
		t.Fatal("involves")
	}
}
