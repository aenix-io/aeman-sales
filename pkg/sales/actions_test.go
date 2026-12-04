package sales

import (
	"reflect"
	"testing"
)

func group(t *testing.T, v View, kind string) []ActionItem {
	t.Helper()
	for _, g := range v.Actions {
		if g.Kind == kind {
			return g.Items
		}
	}
	t.Fatalf("no group %s", kind)
	return nil
}

func itemIDs(items []ActionItem) []string {
	out := []string{}
	for _, it := range items {
		if it.PersonID != "" {
			out = append(out, it.PersonID)
		} else {
			out = append(out, it.CompanyID)
		}
	}
	return out
}

func TestActionGroupsInOrder(t *testing.T) {
	v := Derive(Dataset{Settings: DefaultSettings()}, day)
	var kinds []string
	for _, g := range v.Actions {
		kinds = append(kinds, g.Kind)
		if g.Items == nil || g.Title == "" {
			t.Fatalf("every group has a title and a list: %+v", g)
		}
	}
	want := []string{ActionActNow, ActionCFP, ActionPush, ActionApprove, ActionTask, ActionWrite, ActionConnect, ActionInvite, ActionShare, ActionPing, ActionEngage, ActionNews, ActionUpdate}
	if !reflect.DeepEqual(kinds, want) {
		t.Fatalf("groups %v", kinds)
	}
}

func TestEngageBoundary(t *testing.T) {
	cases := []struct {
		name string
		last string
		want bool
	}{
		{"our last public touch six days ago: not yet", "2026-11-25", false},
		{"seven days ago: like or comment", "2026-11-24", true},
		{"long ago (but not quiet yet, they reacted)", "2026-11-10", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := Dataset{Settings: DefaultSettings(), Companies: []Company{company("c")}, People: []Person{person("p", "c")},
				Touches: []Touch{touch("1", "p", "c", "comment_post", tc.last), touch("2", "p", "c", "reacted", "2026-11-28")}}
			got := len(group(t, Derive(d, day), ActionEngage)) == 1
			if got != tc.want {
				t.Fatalf("engage = %v", got)
			}
		})
	}
}

func TestEngageLoudestFirstAndOncePerPerson(t *testing.T) {
	d := Dataset{
		Settings:  DefaultSettings(),
		Companies: []Company{company("c")},
		People:    []Person{person("quiet", "c"), person("loud", "c"), person("soft", "c")},
		Touches: []Touch{
			touch("1", "quiet", "c", "comment_post", "2026-11-01"), // quiet: pinged, not engaged
			touch("2", "loud", "c", "comment_post", "2026-11-20"),
			touch("3", "soft", "c", "comment_post", "2026-11-20"),
		},
		Signals: []Signal{{ID: "s", CompanyID: "c", PersonID: "loud", Category: SignalPost, Relevance: 3, At: "2026-11-30"}},
	}
	v := Derive(d, day)
	if got := itemIDs(group(t, v, ActionEngage)); !reflect.DeepEqual(got, []string{"loud", "soft"}) {
		t.Fatalf("engage %v", got)
	}
	ping := group(t, v, ActionPing)
	if got := itemIDs(ping); !reflect.DeepEqual(got, []string{"quiet"}) || ping[0].Touch != TouchCommentPost {
		t.Fatalf("ping %+v", ping)
	}
	if ping[0].Reasons[0] != "Quiet for 30 days" {
		t.Fatalf("the reason in words: %v", ping[0].Reasons)
	}
}

func TestShareThePieceMadeForThem(t *testing.T) {
	base := Dataset{
		Settings:  DefaultSettings(),
		Companies: []Company{company("c")},
		People:    []Person{person("p", "c")},
		Content: []Content{
			{ID: "k1", Title: "Piece", Kind: "article", PublishedAt: "2026-11-30", PersonIDs: []string{"p"}, URL: "https://habr.com/x"},
			{ID: "k2", Title: "Draft", Kind: "article", PublishedAt: "2026-12-05", PersonIDs: []string{"p"}},
			{ID: "k3", Title: "Unpublished", Kind: "post", PersonIDs: []string{"p"}},
		},
	}
	items := group(t, Derive(base, day), ActionShare)
	if len(items) != 1 || items[0].ContentID != "k1" || items[0].Touch != TouchContentShared || items[0].URL != "https://habr.com/x" {
		t.Fatalf("only the published piece is shared: %+v", items)
	}
	shared := base
	shared.Touches = []Touch{{ID: "t", PersonID: "p", CompanyID: "c", Kind: TouchContentShared, ContentID: "k1", At: "2026-11-30"}}
	if items := group(t, Derive(shared, day), ActionShare); len(items) != 0 {
		t.Fatalf("shared once is done: %+v", items)
	}
	parked := base
	parked.Companies = []Company{{ID: "c", Name: "c", Segment: SegmentDream100, Parked: true}}
	if items := group(t, Derive(parked, day), ActionShare); len(items) != 0 {
		t.Fatalf("a parked company's people want nothing: %+v", items)
	}
}

func TestContentTouchesCount(t *testing.T) {
	d := Dataset{Settings: DefaultSettings(), Companies: []Company{company("c")}, People: []Person{person("p", "c")},
		Touches: []Touch{
			touch("1", "p", "c", "content_shared", "2026-11-20"),
			touch("2", "p", "c", "comment_post", "2026-11-21"),
			touch("3", "p", "c", "like", "2026-11-22"),
			touch("4", "p", "c", "content_engaged", "2026-11-23"),
		}}
	p := findPerson(t, Derive(d, day), "p")
	if p.OurTouches != 3 || p.TheirReactions != 1 || p.Stage != StageReady {
		t.Fatalf("a shared piece is a public touch, an engaged one a reaction: %+v", p)
	}
}

func TestActionsOfTheOtherGroups(t *testing.T) {
	fresh := func(id string) Company {
		c := company(id)
		c.ResearchedAt, c.PeopleCheckedAt = day, day
		return c
	}
	d := Dataset{
		Settings: DefaultSettings(),
		Companies: []Company{
			fresh("deal"), fresh("news"), fresh("calm"),
			func() Company { c := company("due"); c.ResearchedAt = day; return c }(),
		},
		People: []Person{
			person("buyer", "deal"), person("writer", "news"), person("ready", "news"), person("guest", "calm"),
			{ID: "sci", Name: "sci", Segment: SegmentScience, Employer: "Lab"},
		},
		Touches: []Touch{
			touch("1", "buyer", "deal", "meeting", "2026-11-30"),
			touch("2", "writer", "news", "connect_accepted", "2026-11-20"),
			touch("3", "ready", "news", "comment_post", "2026-11-27"),
			touch("4", "ready", "news", "comment_post", "2026-11-28"),
			touch("5", "ready", "news", "like", "2026-11-29"),
			touch("6", "ready", "news", "reacted", "2026-11-29"),
			touch("7", "guest", "calm", "connect_accepted", "2026-11-20"),
			touch("8", "sci", "", "connect_accepted", "2026-11-10"),
		},
		Signals: []Signal{
			{ID: "s1", CompanyID: "news", Category: SignalNews, Relevance: 2, Title: "They launch a cloud", At: "2026-11-30", URL: "https://n/1"},
			{ID: "s2", CompanyID: "news", PersonID: "writer", Category: SignalAppearance, Format: "talk", Title: "A talk", At: "2026-11-29"},
		},
	}
	v := Derive(d, day)
	if got := itemIDs(group(t, v, ActionPush)); !reflect.DeepEqual(got, []string{"deal"}) {
		t.Fatalf("push %v", got)
	}
	w := group(t, v, ActionWrite)
	if !reflect.DeepEqual(itemIDs(w), []string{"writer"}) || w[0].Touch != TouchOffer || len(w[0].Reasons) != 2 {
		t.Fatalf("write %+v", w)
	}
	if c := group(t, v, ActionConnect); !reflect.DeepEqual(itemIDs(c), []string{"ready"}) || c[0].Touch != TouchConnectSent {
		t.Fatalf("connect %+v", c)
	}
	inv := group(t, v, ActionInvite)
	if !reflect.DeepEqual(itemIDs(inv), []string{"sci", "guest"}) || inv[0].Category != SegmentScience {
		t.Fatalf("invite: the longest connected first, people without a company too: %+v", inv)
	}
	n := group(t, v, ActionNews)
	if !reflect.DeepEqual(itemIDs(n), []string{"news"}) || n[0].Signal == nil || n[0].Signal.ID != "s1" || n[0].URL != "https://n/1" {
		t.Fatalf("news %+v", n)
	}
	u := group(t, v, ActionUpdate)
	if !reflect.DeepEqual(itemIDs(u), []string{"due"}) || u[0].Research || !u[0].People {
		t.Fatalf("update: only the pass still due today: %+v", u)
	}
}

func TestActivityURL(t *testing.T) {
	cases := map[string]string{
		"":                                       "",
		"https://www.linkedin.com/in/anna/":      "https://www.linkedin.com/in/anna/recent-activity/all/",
		"linkedin.com/in/anna":                   "https://linkedin.com/in/anna/recent-activity/all/",
		"https://www.linkedin.com/company/acme/": "https://www.linkedin.com/company/acme/posts/",
	}
	for in, want := range cases {
		if got := ActivityURL(in); got != want {
			t.Errorf("ActivityURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPipedriveTargets(t *testing.T) {
	st := DefaultSettings()
	if got := st.Pipedrive.Target(SegmentDream100); got != (PipedriveTarget{17, 99}) {
		t.Fatalf("dream100 → %v", got)
	}
	if got := st.Pipedrive.Target(SegmentIntegrator); got != (PipedriveTarget{11, 62}) {
		t.Fatalf("integrator → %v", got)
	}
	st.Pipedrive.PipelineID, st.Pipedrive.StageID = 1, 2
	if got := st.Pipedrive.Target(SegmentOther); got != (PipedriveTarget{1, 2}) {
		t.Fatalf("others take the general target: %v", got)
	}
	if got := (Settings{}).Normalized().Pipedrive.Targets; len(got) != 2 {
		t.Fatalf("an old sales.yaml gets the defaults: %v", got)
	}
}

func TestEffectiveSegmentInProgress(t *testing.T) {
	d := Dataset{
		Settings:  DefaultSettings(),
		Companies: []Company{company("c")},
		People:    []Person{person("a", "c"), {ID: "b", Name: "b", Segment: SegmentCommunity}, {ID: "x", Name: "x", CompanyID: "c", Segment: SegmentCommunity}},
		Touches:   []Touch{touch("1", "b", "", "comment_post", "2026-11-30")},
	}
	if p := BuildProgress(d, day, "community", 2); p.Now.People != 2 || p.Weeks[1].Activity.OurTouches != 1 {
		t.Fatalf("community: %+v", p.Now)
	}
	if p := BuildProgress(d, day, "dream100", 2); p.Now.People != 1 {
		t.Fatalf("dream100 keeps only its own: %+v", p.Now)
	}
}

func TestSegmentInfos(t *testing.T) {
	v := Derive(Dataset{Settings: DefaultSettings()}, day)
	var centred, noDeals []Segment
	for _, s := range v.Segments {
		if s.PersonCentred {
			centred = append(centred, s.ID)
		}
		if !s.Deals {
			noDeals = append(noDeals, s.ID)
		}
	}
	if len(v.Segments) != 7 || !reflect.DeepEqual(centred, []Segment{SegmentIndustry, SegmentScience, SegmentFoundation, SegmentCommunity}) ||
		!reflect.DeepEqual(noDeals, []Segment{SegmentFoundation, SegmentCommunity}) {
		t.Fatalf("segments %+v", v.Segments)
	}
}
