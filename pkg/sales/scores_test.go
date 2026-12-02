package sales

import (
	"math"
	"testing"
	"time"
)

func ip(n int) *int { return &n }

func near(a, b float64) bool { return math.Abs(a-b) < 0.051 }

func TestStageBase(t *testing.T) {
	cases := []struct {
		name      string
		stage     PersonStage
		ours, rea int
		want      float64
	}{
		{"cold is zero", StageCold, 0, 0, 0},
		{"warming starts at ten", StageWarming, 0, 0, 10},
		{"three per public touch of ours", StageWarming, 2, 0, 16},
		{"six per reaction of theirs", StageWarming, 0, 1, 16},
		{"our touches count up to five", StageWarming, 9, 0, 25},
		{"their reactions count up to three", StageWarming, 0, 7, 28},
		{"warming never reaches ready's 40", StageWarming, 5, 3, 39},
		{"ready", StageReady, 3, 1, 40},
		{"invited", StageInvited, 0, 0, 45},
		{"connected", StageConnected, 0, 0, 55},
		{"guest", StageGuest, 0, 0, 65},
		{"pitched", StagePitched, 0, 0, 70},
		{"replied", StageReplied, 0, 0, 80},
		{"commercial", StageCommercial, 0, 0, 92},
		{"an unknown stage is cold", PersonStage("x"), 0, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := StageBase(c.stage, c.ours, c.rea); got != c.want {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestPersonWarmthDecay(t *testing.T) {
	const stale = 14
	cases := []struct {
		name   string
		stage  PersonStage
		ours   int
		quiet  *int
		pushed bool
		want   float64
	}{
		{"never touched: no quiet days, no decay", StageCold, 0, nil, false, 0},
		{"a day before stale_days: no decay", StageConnected, 0, ip(13), false, 55},
		{"on stale_days: minus one", StageConnected, 0, ip(14), false, 54},
		{"one per quiet day after", StageConnected, 0, ip(20), false, 48},
		{"never below the previous stage's floor (invited 45)", StageConnected, 0, ip(30), false, 45},
		{"at most minus twenty", StageWarming, 5, ip(60), false, 5},
		{"commercial keeps replied's floor", StageCommercial, 0, ip(60), false, 80},
		{"warming decays down to cold's floor", StageWarming, 1, ip(40), false, 0},
		{"ready decays to warming's floor of ten", StageReady, 3, ip(60), false, 20},
		{"commercial at a pushed company is a hundred", StageCommercial, 0, ip(60), true, 100},
		{"a pushed company does not lift an earlier stage", StageConnected, 0, ip(0), true, 55},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := PersonWarmth(c.stage, c.ours, 0, c.quiet, stale, c.pushed)
			if got != c.want {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestCompanyWarmth(t *testing.T) {
	pv := func(stage PersonStage, w float64) PersonView { return PersonView{Stage: stage, Warmth: w} }
	cases := []struct {
		name   string
		people []PersonView
		page   bool
		pushed bool
		want   float64
	}{
		{"nobody, nothing", nil, false, false, 0},
		{"a company-page touch alone", nil, true, false, 3},
		{"the warmest person", []PersonView{pv(StageWarming, 16), pv(StageCold, 0)}, false, false, 16},
		{"plus five for two people engaged", []PersonView{pv(StageWarming, 16), pv(StageWarming, 13)}, false, false, 21},
		{"plus three for a page touch", []PersonView{pv(StageConnected, 55), pv(StageWarming, 13)}, true, false, 63},
		{"capped at a hundred", []PersonView{pv(StageCommercial, 92), pv(StageReplied, 80)}, true, false, 100},
		{"in Pipedrive is a hundred", nil, false, true, 100},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CompanyWarmth(c.people, c.page, c.pushed); got != c.want {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestInterest(t *testing.T) {
	now, _ := Day(day)
	sig := func(cat SignalCategory, rel int, at string) Signal {
		return Signal{Category: cat, Relevance: rel, At: at}
	}
	cases := []struct {
		name    string
		signals []Signal
		want    float64
	}{
		{"no signals is zero", nil, 0},
		{"one fresh relevance-3 appearance: 100(1-e^-0.5)", []Signal{sig(SignalAppearance, 3, day)}, 39.3},
		{"relevance 1 weighs 4", []Signal{sig(SignalNews, 1, day)}, 7.7},
		{"relevance 2 weighs 12", []Signal{sig(SignalNews, 2, day)}, 21.3},
		{"no relevance counts as 1", []Signal{sig(SignalNews, 0, day)}, 7.7},
		{"a post weighs 0.8", []Signal{sig(SignalPost, 3, day)}, 33.0},
		{"funding weighs 0.6", []Signal{sig(SignalFunding, 3, day)}, 25.9},
		{"other weighs 0.5", []Signal{sig(SignalOther, 3, day)}, 22.1},
		{"half-life: 45 days old weighs half", []Signal{sig(SignalAppearance, 3, "2026-10-17")}, 22.1},
		{"90 days old weighs a quarter", []Signal{sig(SignalAppearance, 3, "2026-09-02")}, 11.8},
		{"a signal dated after today does not count yet", []Signal{sig(SignalAppearance, 3, "2026-12-02")}, 0},
		{"an undated signal does not count", []Signal{sig(SignalAppearance, 3, "")}, 0},
		{"many signals approach but never pass 100", func() []Signal {
			var out []Signal
			for i := 0; i < 40; i++ {
				out = append(out, sig(SignalAppearance, 3, day))
			}
			return out
		}(), 100},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Interest(c.signals, now)
			if !near(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			if got > 100 || got < 0 {
				t.Fatalf("out of range: %v", got)
			}
		})
	}
}

func TestInferSeniority(t *testing.T) {
	cases := []struct {
		title string
		want  Seniority
	}{
		{"", ""},
		{"CEO", SeniorityCSuite},
		{"Co-Founder & CTO", SeniorityCSuite},
		{"Founder", SeniorityCSuite},
		{"CISO", SeniorityCSuite},
		{"Chief Information Officer", SeniorityCSuite},
		{"VP Engineering", SeniorityVP},
		{"Vice President, Cloud", SeniorityVP},
		{"SVP Infrastructure", SeniorityVP},
		{"Head of Platform", SeniorityHead},
		{"Senior Director of Engineering", SeniorityDirector},
		{"Director", SeniorityDirector},
		{"Engineering Manager", SeniorityManager},
		{"Tech Lead", SeniorityManager},
		{"Team Lead, SRE", SeniorityManager},
		{"Principal Engineer", SenioritySenior},
		{"Staff SRE", SenioritySenior},
		{"Sr. DevOps Engineer", SenioritySenior},
		{"Senior Engineer", SenioritySenior},
		{"Engineer", ""},
		{"Leading Edge Researcher", ""}, // "Lead" only as a word
		{"Directory Services Engineer", ""},
		{"Doctoral Researcher", ""}, // "cto" inside a word is no CTO
	}
	for _, c := range cases {
		t.Run(c.title, func(t *testing.T) {
			if got := InferSeniority(c.title); got != c.want {
				t.Fatalf("InferSeniority(%q) = %q, want %q", c.title, got, c.want)
			}
		})
	}
}

func TestNormalizeSeniority(t *testing.T) {
	cases := map[string]Seniority{
		"c_suite": SeniorityCSuite, "C-Suite": SeniorityCSuite, "founder": SeniorityCSuite, "owner": SeniorityCSuite,
		"partner": SeniorityVP, "VP": SeniorityVP, "head": SeniorityHead, "Director": SeniorityDirector,
		"manager": SeniorityManager, "senior": SenioritySenior, "entry": SeniorityEntry, "intern": SeniorityEntry,
		"": "", "unknown": "",
	}
	for in, want := range cases {
		if got := NormalizeSeniority(in); got != want {
			t.Errorf("NormalizeSeniority(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPersonLevel(t *testing.T) {
	if l, inf := PersonLevel(Person{Seniority: SeniorityVP, Title: "CEO"}); l != SeniorityVP || inf {
		t.Fatalf("an explicit seniority wins: %v %v", l, inf)
	}
	if l, inf := PersonLevel(Person{Title: "CEO"}); l != SeniorityCSuite || !inf {
		t.Fatalf("else inferred from the title: %v %v", l, inf)
	}
	if l, inf := PersonLevel(Person{Title: "Engineer"}); l != "" || inf {
		t.Fatalf("nothing to infer: %v %v", l, inf)
	}
}

func TestSizes(t *testing.T) {
	co := []struct {
		name string
		c    Company
		want float64
	}{
		{"unknown is medium", Company{}, 50},
		{"ten employees is the smallest", Company{Employees: 10}, 10},
		{"fewer than ten is still the smallest", Company{Employees: 3}, 10},
		{"a thousand", Company{Employees: 1000}, 55},
		{"a hundred thousand is the largest", Company{Employees: 100000}, 100},
		{"more stays the largest", Company{Employees: 400000}, 100},
		{"revenue when no head count: $1M smallest", Company{RevenueUSD: 1_000_000}, 10},
		{"$100M", Company{RevenueUSD: 100_000_000}, 55},
		{"$10B and more is the largest", Company{RevenueUSD: 50_000_000_000}, 100},
		{"head count wins over revenue", Company{Employees: 10, RevenueUSD: 50_000_000_000}, 10},
	}
	for _, c := range co {
		t.Run(c.name, func(t *testing.T) {
			if got := CompanySize(c.c); !near(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
	if SenioritySize(SeniorityCSuite) != 100 || SenioritySize(SeniorityEntry) != 15 || SenioritySize("") != 25 {
		t.Fatal("seniority sizes")
	}
	prev := 101.0
	for _, s := range Seniorities {
		if SenioritySize(s) >= prev {
			t.Fatalf("sizes fall with seniority: %s", s)
		}
		prev = SenioritySize(s)
	}
}

func TestDeriveScores(t *testing.T) {
	d := Dataset{
		Settings:  DefaultSettings(),
		Companies: []Company{{ID: "c", Name: "c", Segment: SegmentDream100, Employees: 1000}},
		People: []Person{
			{ID: "a", Name: "a", CompanyID: "c", Title: "CTO"},
			{ID: "b", Name: "b", CompanyID: "c"},
			{ID: "s", Name: "s", Segment: SegmentScience, Employer: "A University", Title: "Professor"},
		},
		Touches: []Touch{
			touch("1", "a", "c", "comment_post", "2026-11-25"),
			touch("2", "b", "c", "like", "2026-11-26"),
		},
		Signals: []Signal{
			{ID: "x", CompanyID: "c", PersonID: "a", Category: SignalAppearance, Relevance: 3, At: day},
			{ID: "y", CompanyID: "c", Category: SignalNews, Relevance: 1, At: day},
			{ID: "z", PersonID: "s", Category: SignalPost, Relevance: 3, At: day},
		},
	}
	v := Derive(d, day)
	a := findPerson(t, v, "a")
	if a.Warmth != 13 || !near(a.Interest, 39.3) || a.Level != SeniorityCSuite || !a.LevelInferred || a.Size != 100 || a.Category != SegmentDream100 {
		t.Fatalf("a: %+v", a)
	}
	c := findCompany(t, v, "c")
	// the warmest (13) + 5 for two engaged; interest from all its signals
	if c.Warmth != 18 || !near(c.Interest, Interest(d.Signals[:2], mustDay(day))) || c.Size != 55 {
		t.Fatalf("c: warmth %v interest %v size %v", c.Warmth, c.Interest, c.Size)
	}
	s := findPerson(t, v, "s")
	if s.Category != SegmentScience || !near(s.Interest, 33.0) {
		t.Fatalf("a person of their own segment, with a signal of no company: %+v", s)
	}
}

func mustDay(s string) time.Time {
	t, _ := Day(s)
	return t
}

func TestScoreHistory(t *testing.T) {
	d := Dataset{
		Settings:  DefaultSettings(),
		Companies: []Company{{ID: "c", Name: "c", Segment: SegmentDream100}},
		People:    []Person{{ID: "a", Name: "a", CompanyID: "c"}},
		Touches: []Touch{
			touch("1", "a", "c", "comment_post", "2026-11-10"),
			touch("2", "a", "c", "reacted", "2026-11-24"),
		},
		Signals: []Signal{{ID: "x", CompanyID: "c", PersonID: "a", Category: SignalAppearance, Relevance: 3, At: "2026-11-17"}},
	}
	h := ScoreHistory(d, day, "", "a", 26)
	if len(h) != 26 {
		t.Fatalf("26 weeks: %d", len(h))
	}
	last := h[25]
	if last.WeekStart != "2026-11-30" || last.WeekEnd != day {
		t.Fatalf("this week ends today: %+v", last)
	}
	if h[0].Warmth != 0 || h[0].Interest != 0 {
		t.Fatalf("nothing half a year ago: %+v", h[0])
	}
	// week of 2026-11-09: one comment → 13; of 11-16: the talk lifts interest;
	// of 11-23: their reaction → 19.
	w := func(start string) ScorePoint {
		for _, p := range h {
			if p.WeekStart == start {
				return p
			}
		}
		t.Fatalf("no week %s", start)
		return ScorePoint{}
	}
	if p := w("2026-11-09"); p.Warmth != 13 || p.Interest != 0 || len(p.Touches) != 1 {
		t.Fatalf("11-09: %+v", p)
	}
	if p := w("2026-11-16"); p.Warmth != 13 || p.Interest == 0 || len(p.Signals) != 1 {
		t.Fatalf("11-16: %+v", p)
	}
	if p := w("2026-11-23"); p.Warmth != 19 || len(p.Touches) != 1 {
		t.Fatalf("11-23: %+v", p)
	}
	if ch := ScoreHistory(d, day, "c", "", 4); len(ch) != 4 || ch[3].Warmth != 19 {
		t.Fatalf("company history: %+v", ch)
	}
	if none := ScoreHistory(d, day, "nope", "", 4); len(none) != 0 {
		t.Fatalf("an unknown id has no history: %+v", none)
	}
}
