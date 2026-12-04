# Signals v4: urgency, people, tenders, external events, integrators, feedback anywhere

Owner's request (2026-12-04), in short: commenting the interface is awkward and
most elements and texts cannot be commented; signals need an urgency mark (a
flame when we must go now and offer ourselves, softer marks for the rest);
tender platforms must be watched for tenders; we need to take part in
exhibitions and conferences; a company's record should say through which
integrators it bought (when that is known); a signal should show the person it
is tied to.

## 1. Feedback on any element and any text

Today feedback mode only targets elements marked `data-fb`, so most texts,
cells, chips, buttons and labels cannot be commented.

- In feedback mode, hovering outlines the smallest meaningful element under the
  pointer: a text block, table cell, chip, button, link, input, heading, list
  item, SVG node. `data-fb` stays as the anchor for a stable id, it is no longer
  a requirement.
- The stored element id is `<nearest data-fb or "page"> > <short CSS path>`
  (tag, class, nth-of-type; at most 5 steps from the anchor). The label is the
  element's visible text (as now, via `fbLabel`).
- Selecting text in feedback mode and releasing the mouse opens the comment box
  for that selection; the comment stores the quote (`quote`, up to 300 chars).
- The `?fb=` highlight resolves the new ids (anchor, then path); when the path no
  longer resolves, highlight the anchor; when the quote is present, mark the
  quote's text inside it if found.
- Feedback list shows the quote under the label.
- Backend: `Feedback.Quote string` (`yaml:"quote,omitempty" json:"quote,omitempty"`),
  accepted by the create endpoint and returned everywhere.

## 2. Urgency of a signal

Relevance (1–3) stays the stored value; the interface speaks of urgency:

| relevance | label | mark |
|---|---|---|
| 3 | Act now | a flame icon (inline SVG, warm red), the row gets a thin warm left border |
| 2 | Worth a touch | a smaller ember icon (inline SVG, amber) |
| 1 | Background | a muted dot |

- Replace the three dots everywhere signals are shown: Signals screen, dossier
  timelines, Actions/Today, side panel. The words are in the aria-label and a
  tooltip; colour never carries alone.
- Signals screen: the relevance select becomes a segmented filter
  `All / Act now / Worth a touch / Background` with counts; default order is
  urgency, then date (newest first), with a toggle to sort by date only.
- A tender whose deadline is within 14 days counts as Act now regardless of
  stored relevance (derived on the server, `urgency` field in the state JSON).
- Actions/Today: Act now signals of the last 14 days come first.

## 3. The person a signal is tied to

- In every signal row, after the company, a person chip: name and title, linking
  to the person dossier when `person_id` is set.
- When only `person_name` is set, show the name muted with the tooltip
  "Not in the list" and a small "Link" action (can_write) that opens a picker of
  the company's people (and a search across all people) and saves `person_id`.
- Server: when a signal arrives (REST or MCP `sales_add_signals`) with
  `person_name` and no `person_id`, link it to a person of that company whose
  name matches (case- and accent-insensitive, full name); if exactly one
  matches. Same for people without a company in person-centred segments.

## 4. Tenders

- New signal category `tender`. Extra fields on `Signal`, all optional:
  `deadline` (date), `buyer` (name of the contracting authority),
  `platform` (TED, SAM.gov, CanadaBuys, simap.ch, service.bund.de, BOAMP,
  Contracts Finder / Find a Tender, Etimad, Tejari/UAE portals …),
  `notice_id`, `value` (free text with currency), `lots` (free text).
- A tender may have no tracked company: `company_id` empty, `buyer` set. Such a
  row offers "Add as company" (can_write), which creates the company (segment
  dream100, tier 2, region from the platform's country when known) and links
  the signal.
- Signals screen: category filter has Tenders; tender rows show buyer,
  platform, deadline with days left (red under 7, amber under 14), value.
- MCP: `sales_add_signals` documents and accepts the tender fields;
  `sales_research_batch` instructions mention checking tender platforms for the
  company (as buyer) and for open tenders matching private cloud, Kubernetes,
  VMware replacement, virtualisation, sovereign cloud, GPU/AI infrastructure.

## 5. External events: conferences and exhibitions

Events are today only ours. They become all events we care about.

- `Event` gets: `kind` (`ours`, `conference`, `exhibition`, `meetup`,
  `webinar`; empty means `ours` for old data), `role` (`organising`,
  `speaking`, `exhibiting`, `attending`, `considering`), `cfp_deadline` (date),
  `cfp_url`, `region` (`na`, `eu`, `me`, `other`), `cost` (free text),
  `company_ids` and `person_ids` (who from our list speaks, exhibits or
  attends, with optional `presence` notes per id as free text in `notes`).
- New top-level tab **Events** (between Signals and Alumni): upcoming first,
  grouped by month; filters by kind, role and region; each row shows dates,
  place, our role, CFP deadline with days left, and chips of our companies and
  people there (links to dossiers). Past events collapse under "Past".
  Add and edit through the existing EventForm extended with the new fields.
- An event with an open CFP closing within 21 days appears in Actions/Today as
  "CFP closes in N days".
- Company and person dossiers show "Events" where they appear.
- MCP: `sales_add_event` accepts the new fields; new `sales_update_event`
  (id + any fields; ids lists replace) and `sales_list_events` (filters: from,
  kind, region).

## 6. Integrators a company bought through

- `Company.Integrators []IntegratorLink` with
  `company_id` (when the integrator is tracked), `name`, `what` (what was
  delivered: e.g. "OpenShift rollout 2024"), `url` (source), `at` (date, may be
  a year).
- Company dossier: a section "Delivered through" listing the links (integrator
  name linking to its dossier when tracked, what, source link). can_write can
  add and remove.
- Integrator dossier: the reverse, "Customers we know of", derived on the server
  (`customers` in the state for integrator companies, or computed on the client).
- MCP: new `sales_add_integrator_links` (`links: [{company_id, integrator_company_id?, name, what, url, at}]`),
  matching `name` to a tracked integrator by name when no id is given.

## Constraints

- Code, comments, UI text and docs in English. No explanatory banners in the UI.
- Keep the existing style: pure helpers with unit tests, smoke tests for
  screens (renderToStaticMarkup), Go tests for model, derive and MCP tools.
- `make lint`, `make test`, `make test-web` green before every push.
- Data compatibility: old YAML without the new fields must load unchanged.
