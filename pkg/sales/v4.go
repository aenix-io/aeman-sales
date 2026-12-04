package sales

import (
	"sort"
	"strings"
	"time"
	"unicode"
)

// What v4 adds to the derived view: the urgency of a signal (a tender about
// to close is urgent whatever its relevance), the person a signal names
// matched to the list, and the customers an integrator is known to have
// delivered to. Design: docs/design/signals-v4.md.

// The urgencies of a signal: relevance as the interface speaks of it.
const (
	UrgencyBackground = 1 // background
	UrgencyTouch      = 2 // worth a touch
	UrgencyNow        = 3 // act now
)

// TenderUrgentDays is how close a tender's deadline makes it urgent.
const TenderUrgentDays = 14

// ActNowDays is how far back the act-now signals of the Actions list reach.
const ActNowDays = 14

// CFPAheadDays is how close a call for papers has to close to be listed
// among the actions.
const CFPAheadDays = 21

// EventNowDays and EventSoonDays are how close an event makes a presence
// at it urgent: a person of ours speaking there is act now within
// EventNowDays and worth a touch within EventSoonDays; any other presence
// (exhibiting, sponsoring, attending, a company's speaking slot) is worth
// a touch within EventNowDays and background otherwise.
const (
	EventNowDays  = 30
	EventSoonDays = 90
)

// SignalView is a signal with its urgency; for a tender the days left until
// the deadline, for a presence at an event the days until it starts.
type SignalView struct {
	Signal
	Urgency   int  `json:"urgency"`
	DaysLeft  *int `json:"days_left,omitempty"`
	EventDays *int `json:"event_days,omitempty"`
}

// Urgency is a signal's urgency on a day: its relevance (1 when unset); act
// now for a tender whose deadline is within TenderUrgentDays. A presence at
// an event (the one the signal names, when known) takes its urgency from the
// event instead: a person of ours speaking is act now within EventNowDays of
// its start and worth a touch within EventSoonDays; any other presence is
// worth a touch within EventNowDays; else both are background.
func Urgency(s Signal, event *Event, now time.Time) int {
	u := min(max(s.Relevance, UrgencyBackground), UrgencyNow)
	if left, ok := tenderDaysLeft(s, now); ok && left >= 0 && left <= TenderUrgentDays {
		return UrgencyNow
	}
	if days, ok := eventDays(event, now); ok {
		talk := s.Presence == PresenceSpeaking && (s.PersonID != "" || strings.TrimSpace(s.PersonName) != "")
		switch {
		case days < 0:
			return UrgencyBackground
		case talk && days <= EventNowDays:
			return UrgencyNow
		case talk && days <= EventSoonDays, !talk && days <= EventNowDays:
			return UrgencyTouch
		}
		return UrgencyBackground
	}
	return u
}

// tenderDaysLeft is the days from now to a tender's deadline.
func tenderDaysLeft(s Signal, now time.Time) (int, bool) {
	if s.Category != SignalTender {
		return 0, false
	}
	d, ok := Day(s.Deadline)
	if !ok {
		return 0, false
	}
	return daysBetween(now, d), true
}

// eventDays is the days from now to an event's start; an event under way
// counts as today.
func eventDays(e *Event, now time.Time) (int, bool) {
	if e == nil {
		return 0, false
	}
	start, ok := Day(e.Date)
	if !ok {
		return 0, false
	}
	days := daysBetween(now, start)
	if end, ok := Day(e.EndDate); ok && days < 0 && daysBetween(now, end) >= 0 {
		days = 0
	}
	return days, true
}

func deriveSignals(signals []Signal, events []Event, now time.Time) []SignalView {
	byID := map[string]*Event{}
	for i := range events {
		byID[events[i].ID] = &events[i]
	}
	out := make([]SignalView, 0, len(signals))
	for _, s := range signals {
		var e *Event
		if s.EventID != "" {
			e = byID[s.EventID]
		}
		v := SignalView{Signal: s, Urgency: Urgency(s, e, now)}
		if left, ok := tenderDaysLeft(s, now); ok {
			v.DaysLeft = &left
		}
		if days, ok := eventDays(e, now); ok {
			v.EventDays = &days
		}
		out = append(out, v)
	}
	return out
}

// Customer is a company an integrator delivered to, as the customer's
// record says.
type Customer struct {
	CompanyID string `json:"company_id"`
	Name      string `json:"name"`
	What      string `json:"what,omitempty"`
	URL       string `json:"url,omitempty"`
	At        string `json:"at,omitempty"`
}

// customersOf maps each tracked integrator to the companies that name it.
func customersOf(companies []Company) map[string][]Customer {
	out := map[string][]Customer{}
	for _, c := range companies {
		for _, l := range c.Integrators {
			if l.CompanyID == "" || l.CompanyID == c.ID {
				continue
			}
			out[l.CompanyID] = append(out[l.CompanyID], Customer{CompanyID: c.ID, Name: c.Name, What: l.What, URL: l.URL, At: l.At})
		}
	}
	for id := range out {
		list := out[id]
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].At != list[j].At {
				return list[i].At > list[j].At
			}
			return lessName(list[i].Name, list[j].Name)
		})
	}
	return out
}

// foldAccents maps the accented Latin letters to their base letter.
var foldAccents = func() map[rune]string {
	pairs := []string{
		"àáâãäåāăą", "a", "çćĉċč", "c", "ďđ", "d", "èéêëēĕėęě", "e", "ĝğġģ", "g", "ĥħ", "h",
		"ìíîïĩīĭįı", "i", "ĵ", "j", "ķ", "k", "ĺļľŀł", "l", "ñńņňŉ", "n", "òóôõöøōŏő", "o",
		"ŕŗř", "r", "śŝşšș", "s", "ţťŧț", "t", "ùúûüũūŭůűų", "u", "ŵ", "w", "ýÿŷ", "y", "źżž", "z",
		"ß", "ss", "æ", "ae", "œ", "oe", "þ", "th", "ð", "d",
	}
	m := map[rune]string{}
	for i := 0; i < len(pairs); i += 2 {
		for _, r := range pairs[i] {
			m[r] = pairs[i+1]
		}
	}
	return m
}()

// PersonNameKey is a full name compared case- and accent-insensitively:
// lower case, accents folded, words of letters and digits joined by one
// space ("José  María-López" is "jose maria lopez").
func PersonNameKey(s string) string {
	var words []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			words = append(words, b.String())
			b.Reset()
		}
	}
	for _, r := range strings.ToLower(s) {
		switch {
		case foldAccents[r] != "":
			b.WriteString(foldAccents[r])
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case r == '\'' || r == '’':
			// "O'Brien" is one word
		default:
			flush()
		}
	}
	flush()
	return strings.Join(words, " ")
}

// MatchPerson finds the one person a signal's person_name stands for: of the
// company's people when it names a company, else of the people without a
// company in the person-centred segments. Found only when exactly one name
// matches.
func MatchPerson(people []Person, companyID, name string) (Person, bool) {
	key := PersonNameKey(name)
	if key == "" {
		return Person{}, false
	}
	var found []Person
	for _, p := range people {
		if companyID != "" && p.CompanyID != companyID {
			continue
		}
		if companyID == "" && (p.CompanyID != "" || !p.Segment.PersonCentred()) {
			continue
		}
		if PersonNameKey(p.Name) == key {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		return Person{}, false
	}
	return found[0], true
}

// FindIntegrator is the tracked integrator of a name (compared as company
// names are), when exactly one matches.
func FindIntegrator(companies []Company, name string) (Company, bool) {
	key := NameKey(name)
	if key == "" {
		return Company{}, false
	}
	var found []Company
	for _, c := range companies {
		if c.Segment == SegmentIntegrator && NameKey(c.Name) == key {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		return Company{}, false
	}
	return found[0], true
}

// ---- actions: act now and the closing calls for papers ----

// actNow: the act-now signals of the last ActNowDays days and the tenders
// closing soon, the soonest deadline first, then the newest.
func (b *actionBuilder) actNow() {
	from := addDays(b.now, -ActNowDays)
	var rows []SignalView
	for _, s := range b.v.Signals {
		if s.Urgency < UrgencyNow || (dayKey(s.At) < from && s.DaysLeft == nil && s.EventDays == nil) {
			continue
		}
		if c, ok := b.companies[s.CompanyID]; ok && c.Parked {
			continue
		}
		rows = append(rows, s)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, c := rows[i].DaysLeft, rows[j].DaysLeft
		switch {
		case a != nil && c != nil && *a != *c:
			return *a < *c
		case (a != nil) != (c != nil):
			return a != nil
		}
		return dayKey(rows[i].At) > dayKey(rows[j].At)
	})
	for _, s := range rows {
		it := b.signalItem(s)
		b.groups[ActionActNow] = append(b.groups[ActionActNow], it)
		b.shownSignals[s.ID] = true
		if it.PersonID != "" {
			b.shownPeople[it.PersonID] = true
		}
	}
}

// signalItem is an act-now row: the person the signal names, else its
// company, else (a tender without a tracked company) the signal alone.
func (b *actionBuilder) signalItem(s SignalView) ActionItem {
	reasons := []string{s.Title}
	if s.DaysLeft != nil {
		reasons = append(reasons, "Tender closes "+inDays(*s.DaysLeft))
	}
	if s.Summary != "" {
		reasons = append(reasons, s.Summary)
	}
	var it ActionItem
	if p, ok := b.people[s.PersonID]; ok {
		it = b.personItem(p, "", reasons...)
	} else if c, ok := b.companies[s.CompanyID]; ok {
		it = companyItem(c, "", reasons...)
	} else {
		it = ActionItem{Reasons: reasons}
	}
	if s.CompanyID != "" {
		it.CompanyID = s.CompanyID
	}
	it.Signal = &SignalRef{ID: s.ID, At: dayKey(s.At), Title: s.Title}
	it.URL = s.URL
	return it
}

// cfp: the calls for papers closing within CFPAheadDays, the soonest first.
func (b *actionBuilder) cfp() {
	until := addDays(b.now, CFPAheadDays)
	events := append([]Event(nil), b.v.Events...)
	sort.SliceStable(events, func(i, j int) bool { return events[i].CFPDeadline < events[j].CFPDeadline })
	for _, e := range events {
		k := dayKey(e.CFPDeadline)
		if k == "" || k < b.today || k > until {
			continue
		}
		url := e.CFPURL
		if url == "" {
			url = e.URL
		}
		b.groups[ActionCFP] = append(b.groups[ActionCFP], ActionItem{EventID: e.ID, Reasons: []string{"CFP closes " + inDays(daysBetween(b.now, mustDayOf(k)))}, URL: url})
	}
}

// inDays says a number of days ahead in words.
func inDays(n int) string {
	switch {
	case n < 0:
		return plural(-n, "day ago", "days ago")
	case n == 0:
		return "today"
	case n == 1:
		return "tomorrow"
	}
	return "in " + plural(n, "day", "days")
}
