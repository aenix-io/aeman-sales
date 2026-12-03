package sales

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func ids() func() string {
	n := 0
	return func() string { n++; return fmt.Sprintf("new%02d", n) }
}

const apolloPeople = "\ufeffFirst Name,Last Name,Title,Company,Email,Person Linkedin Url,Website,Company Linkedin Url,City,Country,Apollo Contact Id,Apollo Account Id\n" +
	"Anna,Berg,Head of Platform,Acme GmbH,anna@acme.com,https://www.linkedin.com/in/annaberg/,https://www.acme.com,https://linkedin.com/company/acme,Berlin,Germany,c1,a1\n" +
	"Bo,Chen,CTO,\"Beta, Inc.\",bo@beta.io,linkedin.com/in/bochen,beta.io,,,,c2,a2\n" +
	",,Nobody,Acme GmbH,,,,,,,,\n"

func TestParseCSVReadsApolloPeopleExport(t *testing.T) {
	format, companies, people, err := ParseCSV(apolloPeople)
	if err != nil || format != "people" || len(companies) != 0 || len(people) != 3 {
		t.Fatalf("format %q, %d companies, %d people, err %v", format, len(companies), len(people), err)
	}
	a := people[0]
	if a.Name != "Anna Berg" || a.Title != "Head of Platform" || a.Location != "Berlin, Germany" || a.ApolloID != "c1" ||
		a.Company.Name != "Acme GmbH" || a.Company.ApolloID != "a1" || a.Company.Domain != "https://www.acme.com" {
		t.Fatalf("first row = %+v", a)
	}
	if people[1].Company.Name != "Beta, Inc." {
		t.Fatalf("a quoted comma is part of the name: %q", people[1].Company.Name)
	}
}

func TestParseCSVReadsCompanyExportAndRefusesStrangers(t *testing.T) {
	format, companies, _, err := ParseCSV("Company,Website,# Employees,Apollo Account Id\nAcme,acme.com,40,a1\n")
	if err != nil || format != "companies" || len(companies) != 1 || companies[0].ApolloID != "a1" {
		t.Fatalf("format %q companies %+v err %v", format, companies, err)
	}
	if _, _, _, err := ParseCSV("foo,bar\n1,2\n"); !errors.Is(err, ErrUnknownCSV) {
		t.Fatalf("err = %v, want ErrUnknownCSV", err)
	}
}

func TestNormalizers(t *testing.T) {
	for in, want := range map[string]string{"https://www.Acme.com/about": "acme.com", "acme.com": "acme.com", "": "", "http://sub.acme.co.uk": "sub.acme.co.uk"} {
		if got := NormalizeDomain(in); got != want {
			t.Errorf("NormalizeDomain(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"https://www.linkedin.com/in/AnnaBerg/": "linkedin.com/in/annaberg",
		"linkedin.com/in/annaberg?trk=x":        "linkedin.com/in/annaberg",
		"https://de.linkedin.com/in/annaberg":   "linkedin.com/in/annaberg",
	} {
		if got := LinkedInKey(in); got != want {
			t.Errorf("LinkedInKey(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"Acme GmbH": "acme", "Beta, Inc.": "beta", "Gamma s.r.o.": "gamma", "AG": "ag", "Open Innovation AI": "open innovation ai"} {
		if got := NameKey(in); got != want {
			t.Errorf("NameKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPlanImportCreatesCompaniesAndPeopleOnce(t *testing.T) {
	format, cs, ps, _ := ParseCSV(apolloPeople)
	plan := PlanImport(Dataset{}, format, cs, ps, ImportOptions{Segment: SegmentIntegrator, Tier: 2, By: "tim", NewID: ids()})
	if plan.Created != (ImportCounts{Companies: 2, People: 2}) || plan.Skipped != 1 {
		t.Fatalf("created %+v skipped %d rows %+v", plan.Created, plan.Skipped, plan.Rows)
	}
	if len(plan.Companies) != 2 || plan.Companies[0].Segment != SegmentIntegrator || plan.Companies[0].Tier != 2 || plan.Companies[0].Domain != "acme.com" {
		t.Fatalf("companies %+v", plan.Companies)
	}
	if plan.People[0].CompanyID != plan.Companies[0].ID {
		t.Fatal("a person must point at the company created for them")
	}
}

func TestPlanImportMatchesWhatIsOnRecordAndOnlyFillsBlanks(t *testing.T) {
	d := Dataset{
		Companies: []Company{{ID: "acme", Name: "ACME", Domain: "acme.com", Segment: SegmentDream100, Notes: "hand notes"}},
		People: []Person{
			{ID: "anna", Name: "Anna Berg", CompanyID: "acme", Title: "Platform Lead", LinkedIn: "https://linkedin.com/in/annaberg"},
			{ID: "bo", Name: "Bo Chen", CompanyID: "acme", Email: "bo@beta.io"},
		},
	}
	format, cs, ps, _ := ParseCSV(apolloPeople)
	plan := PlanImport(d, format, cs, ps, ImportOptions{Segment: SegmentIntegrator, NewID: ids()})

	if plan.Created.People != 0 {
		t.Fatalf("both people are on record (LinkedIn, email): %+v", plan.Rows)
	}
	var anna, bo ImportRow
	for _, r := range plan.Rows {
		switch r.Name {
		case "Anna Berg":
			anna = r
		case "Bo Chen":
			bo = r
		}
	}
	if anna.Action != "update" || strings.Join(anna.Changes, ",") != "email,location,apollo_id" || !strings.Contains(anna.Reason, "title in Apollo: Head of Platform") {
		t.Fatalf("anna: %+v — the title is not overwritten, only reported", anna)
	}
	if !strings.Contains(bo.Reason, "Apollo places them at Beta, Inc. now") {
		t.Fatalf("bo moved companies in Apollo and must not be moved silently: %+v", bo)
	}
	for _, p := range plan.People {
		if p.ID == "bo" && p.CompanyID != "acme" {
			t.Fatal("bo was moved by an import")
		}
	}
	for _, c := range plan.Companies {
		if c.ID == "acme" && (c.Segment != SegmentDream100 || c.Notes != "hand notes" || c.ApolloID != "a1") {
			t.Fatalf("acme matched by domain keeps its segment and notes and gains the Apollo id: %+v", c)
		}
	}
}

func TestPlanImportTwiceIsANoOp(t *testing.T) {
	format, cs, ps, _ := ParseCSV(apolloPeople)
	first := PlanImport(Dataset{}, format, cs, ps, ImportOptions{Segment: SegmentDream100, NewID: ids()})
	again := PlanImport(Dataset{Companies: first.Companies, People: first.People}, format, cs, ps, ImportOptions{Segment: SegmentDream100, NewID: ids()})
	if again.Created != (ImportCounts{}) || again.Updated != (ImportCounts{}) || len(again.Companies) != 0 || len(again.People) != 0 {
		t.Fatalf("a repeated import changed things: %+v", again)
	}
}

func TestParseCSVSniffsTheDelimiter(t *testing.T) {
	for name, data := range map[string]string{
		"pipes":      "Company|Name|Title|LinkedInURL\nCore42|Ann Lee|CTO, Core42|https://linkedin.com/in/ann\n",
		"semicolons": "Company;Name;Title;LinkedInURL\nCore42;Ann Lee;CTO, Core42;https://linkedin.com/in/ann\n",
		"tabs":       "Company\tName\tTitle\tLinkedInURL\nCore42\tAnn Lee\tCTO, Core42\thttps://linkedin.com/in/ann\n",
	} {
		t.Run(name, func(t *testing.T) {
			format, _, people, err := ParseCSV(data)
			if err != nil || format != "people" || len(people) != 1 {
				t.Fatalf("format %q people %d err %v", format, len(people), err)
			}
			p := people[0]
			if p.Name != "Ann Lee" || p.Title != "CTO, Core42" || p.Company.Name != "Core42" || p.LinkedIn != "https://linkedin.com/in/ann" {
				t.Fatalf("a comma inside a field of another delimiter stays text: %+v", p)
			}
		})
	}
}

func TestParseCSVReadsApolloSizesAndSeniority(t *testing.T) {
	csv := "First Name,Last Name,Title,Seniority,Company,# Employees,Annual Revenue,Industry,Country,Company Country\n" +
		"Anna,Berg,Head of Platform,head,Acme GmbH,\"1,200\",$45.5M,Information Technology & Services,Germany,Switzerland\n" +
		"Bo,Chen,CTO,,Beta,,,,,\n"
	_, _, people, err := ParseCSV(csv)
	if err != nil || len(people) != 2 {
		t.Fatalf("people %+v err %v", people, err)
	}
	a := people[0]
	if a.Seniority != "head" || a.Company.Employees != 1200 || a.Company.RevenueUSD != 45_500_000 ||
		a.Company.Industry != "Information Technology & Services" || a.Company.Country != "Switzerland" {
		t.Fatalf("first row = %+v", a)
	}
	_, companies, _, err := ParseCSV("Company,# Employees,Annual Revenue,Industry,Country\nAcme,40,1200000,Software,Czechia\n")
	if err != nil || companies[0].Employees != 40 || companies[0].RevenueUSD != 1_200_000 || companies[0].Country != "Czechia" || companies[0].Industry != "Software" {
		t.Fatalf("companies %+v err %v", companies, err)
	}
}

func TestParseAmount(t *testing.T) {
	cases := map[string]int64{"": 0, "40": 40, "1,200": 1200, "$45.5M": 45_500_000, "2B": 2_000_000_000, "500K": 500_000, "n/a": 0, "1 000 000": 1_000_000}
	for in, want := range cases {
		if got := parseAmount(in); got != want {
			t.Errorf("parseAmount(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestImportFillsSizesAndSeniority(t *testing.T) {
	d := Dataset{
		Companies: []Company{{ID: "c", Name: "Acme", Segment: SegmentDream100, Employees: 50}},
		People:    []Person{{ID: "p", Name: "Anna Berg", CompanyID: "c"}},
	}
	plan := PlanImport(d, "people", nil, []PersonRecord{{Name: "Anna Berg", Seniority: "head",
		Company: CompanyRecord{Name: "Acme", Employees: 1200, RevenueUSD: 9, Industry: "Software", Country: "DE"}}},
		ImportOptions{Segment: SegmentDream100, NewID: ids()})
	if len(plan.Companies) != 1 || plan.Companies[0].Employees != 50 || plan.Companies[0].RevenueUSD != 9 || plan.Companies[0].Industry != "Software" || plan.Companies[0].Country != "DE" {
		t.Fatalf("a head count on record is kept, the blanks filled: %+v", plan.Companies)
	}
	if len(plan.People) != 1 || plan.People[0].Seniority != SeniorityHead {
		t.Fatalf("seniority filled: %+v", plan.People)
	}
	created := PlanImport(Dataset{}, "people", nil, []PersonRecord{{Name: "Bo", Seniority: "founder", Company: CompanyRecord{Name: "Beta", Employees: 30}}},
		ImportOptions{Segment: SegmentDream100, NewID: ids()})
	if created.People[0].Seniority != SeniorityCSuite || created.Companies[0].Employees != 30 {
		t.Fatalf("created: %+v %+v", created.People, created.Companies)
	}
}

const mapPeople = "Full Name,Title,Seniority,Company,Website,Company Linkedin Url,Person Linkedin Url,Email,City,Country,Apollo Contact Id,Segment,Tier,Tags,Role,Notes,Source\n" +
	"Anna Berg,Head of Cloud,head,Acme,acme.com,,https://www.linkedin.com/in/annaberg/,anna@acme.com,Berlin,Germany,c1,integrator,1,region:eu; KCSP,decision_maker,Runs the practice,https://cncf.io/kcsp\n" +
	"Cleo Dunn,Ambassador,,Independent,,,https://www.linkedin.com/in/cleo/,,Toronto,Canada,c2,community,T2,region:ca;cncf-ambassador,,Hosts Cloud Native Toronto,https://cncf.io/people/ambassadors\n" +
	"Dan Eck,Consultant,,Independent,,,https://www.linkedin.com/in/dan/,,,,c3,industry,3,consultant,,,apollo\n"

func TestImportReadsRowSegmentTierTagsRoleNotes(t *testing.T) {
	format, cs, ps, err := ParseCSV(mapPeople)
	if err != nil || format != "people" || len(ps) != 3 {
		t.Fatalf("parse: %v %s %d", err, format, len(ps))
	}
	if ps[1].Tier != 2 || strings.Join(ps[0].Tags, "|") != "region:eu|kcsp" || ps[0].Role != "decision_maker" {
		t.Fatalf("row fields: %+v", ps)
	}
	plan := PlanImport(Dataset{}, format, cs, ps, ImportOptions{Segment: SegmentDream100, Tier: 3, NewID: ids()})
	if plan.Created != (ImportCounts{Companies: 1, People: 3}) {
		t.Fatalf("one company for the integrator only, three people: %+v rows %+v", plan.Created, plan.Rows)
	}
	co := plan.Companies[0]
	if co.Name != "Acme" || co.Segment != SegmentIntegrator || co.Tier != 3 {
		t.Fatalf("the row's segment makes the company; the company tier is the import's: %+v", co)
	}
	anna, cleo, dan := plan.People[0], plan.People[1], plan.People[2]
	if anna.CompanyID != co.ID || anna.Segment != "" || anna.Tier != 1 || anna.Role != RoleDecisionMaker || anna.Notes != "Runs the practice" || anna.Source != "https://cncf.io/kcsp" {
		t.Fatalf("anna: %+v", anna)
	}
	if cleo.CompanyID != "" || cleo.Employer != "Independent" || cleo.Segment != SegmentCommunity || cleo.Tier != 2 {
		t.Fatalf("a community person keeps no account of their employer: %+v", cleo)
	}
	if dan.Segment != SegmentIndustry || dan.CompanyID != "" {
		t.Fatalf("dan: %+v", dan)
	}

	// A second pass adds tags and fills blanks, never overwrites.
	d := Dataset{Companies: plan.Companies, People: plan.People}
	again := PlanImport(d, "people", nil, []PersonRecord{{Name: "Anna Berg", LinkedIn: "linkedin.com/in/annaberg", Tags: []string{"region:eu", "vexpert"},
		Role: "champion", Notes: "other", Tier: 3, Segment: "integrator", Company: CompanyRecord{Name: "Acme"}}}, ImportOptions{Segment: SegmentDream100, NewID: ids()})
	if len(again.People) != 1 {
		t.Fatalf("rows %+v", again.Rows)
	}
	p := again.People[0]
	if strings.Join(p.Tags, "|") != "region:eu|kcsp|vexpert" || p.Role != RoleDecisionMaker || p.Notes != "Runs the practice" || p.Tier != 1 {
		t.Fatalf("merge: %+v", p)
	}
	if again.Rows[0].Action != "update" || strings.Join(again.Rows[0].Changes, ",") != "tags" {
		t.Fatalf("row %+v", again.Rows[0])
	}
}

func TestImportPersonCentredLinksATrackedEmployer(t *testing.T) {
	d := Dataset{Companies: []Company{{ID: "cn", Name: "CNCF", Domain: "cncf.io", Segment: SegmentFoundation}}}
	plan := PlanImport(d, "people", nil, []PersonRecord{
		{Name: "Eve", Segment: "foundation", Company: CompanyRecord{Name: "CNCF", Domain: "cncf.io"}},
		{Name: "Fay", Segment: "community", Company: CompanyRecord{Name: "CNCF"}},
	}, ImportOptions{Segment: SegmentDream100, NewID: ids()})
	if plan.Created.Companies != 0 || plan.People[0].CompanyID != "cn" || plan.People[0].Segment != "" {
		t.Fatalf("eve: %+v", plan.People)
	}
	if plan.People[1].CompanyID != "cn" || plan.People[1].Segment != SegmentCommunity {
		t.Fatalf("fay keeps her own segment: %+v", plan.People[1])
	}
}

func TestSplitTags(t *testing.T) {
	if got := strings.Join(SplitTags(" A; b ,a|| c "), "|"); got != "a|b|c" {
		t.Fatal(got)
	}
}
