// Package connectors is the sales module's layer of outside services: one
// interface per kind (CRM, enricher, mailbox, warm-up), a registry filled
// from the configuration with every connector optional, and the
// capabilities it reports to the UI and MCP so that a missing connector
// hides its controls instead of failing. LinkedIn has no connector by
// decision: its steps become tasks for a person.
//
// Every client here holds a secret (an API key, an OAuth token); the
// errors they return pass through Redact, and the tests of each check
// that no secret reaches an error. Design: docs/design/sales.md, "v3".
package connectors

import (
	"context"

	"github.com/aenix-io/aeman-sales/internal/pipedrive"
	model "github.com/aenix-io/aeman-sales/pkg/sales"
)

// CRM is where a company goes once it answers commercially: Pipedrive.
type CRM interface {
	Configured() bool
	AppURL() string
	DealURL(id int64) string
	Pipelines(ctx context.Context) ([]model.PDPipeline, error)
	Stages(ctx context.Context) ([]model.PDStage, error)
	Deals(ctx context.Context) ([]model.PDDeal, error)
	FindOrCreateOrg(ctx context.Context, name string) (int64, error)
	CreatePerson(ctx context.Context, p pipedrive.NewPerson) (int64, error)
	CreateDeal(ctx context.Context, d pipedrive.NewDeal) (int64, error)
	AddNote(ctx context.Context, dealID, orgID int64, html string) error
}

// Candidate is a person an enricher found or enriched.
type Candidate struct {
	ExternalID string `json:"external_id,omitempty"`
	Name       string `json:"name"`
	Title      string `json:"title,omitempty"`
	Seniority  string `json:"seniority,omitempty"`
	LinkedIn   string `json:"linkedin,omitempty"`
	Email      string `json:"email,omitempty"`
	HasEmail   bool   `json:"has_email,omitempty"`
	Company    string `json:"company,omitempty"`
	Domain     string `json:"domain,omitempty"`
	Location   string `json:"location,omitempty"`
	Source     string `json:"source"`
}

// CompanyFacts are what an enricher knows of a company.
type CompanyFacts struct {
	ExternalID string `json:"external_id,omitempty"`
	Name       string `json:"name,omitempty"`
	Domain     string `json:"domain,omitempty"`
	LinkedIn   string `json:"linkedin,omitempty"`
	Industry   string `json:"industry,omitempty"`
	Country    string `json:"country,omitempty"`
	Employees  int    `json:"employees,omitempty"`
	RevenueUSD int64  `json:"revenue_usd,omitempty"`
	Source     string `json:"source"`
}

// PersonQuery names a person to enrich by what we know of them.
type PersonQuery struct {
	ExternalID string `json:"external_id,omitempty"`
	Email      string `json:"email,omitempty"`
	LinkedIn   string `json:"linkedin,omitempty"`
	Name       string `json:"name,omitempty"`
	Domain     string `json:"domain,omitempty"`
}

// Search is a people search at a company.
type Search struct {
	Domain      string
	Company     string
	Titles      []string
	Seniorities []string
	Limit       int
}

// The operations an enricher prices.
const (
	OpSearch        = "search"
	OpEnrichPerson  = "enrich_person"
	OpEnrichCompany = "enrich_company"
)

// Enricher finds and fills people and companies: Apollo, Clay.
type Enricher interface {
	Name() string
	// Cost is the credits n operations of a kind will spend, for a dry run
	// and the budget check before the call.
	Cost(op string, n int) int
	SearchPeople(ctx context.Context, q Search) ([]Candidate, error)
	// EnrichPeople answers in the order asked; a person nobody matched is
	// an empty candidate in their place.
	EnrichPeople(ctx context.Context, qs []PersonQuery) ([]Candidate, error)
	EnrichCompany(ctx context.Context, domain string) (CompanyFacts, error)
}

// Message is an email to send. ThreadOf continues a thread (the provider's
// thread id), InReplyTo the message it answers.
type Message struct {
	FromName  string
	To        string
	Subject   string
	Body      string
	ThreadOf  string
	InReplyTo string
}

// Sent is what the provider says of a sent message.
type Sent struct {
	MessageID string
	ThreadID  string
}

// Incoming is a message that arrived in a mailbox.
type Incoming struct {
	ID            string
	ThreadID      string
	From          string
	Subject       string
	Snippet       string
	AutoSubmitted string
	At            string // RFC 3339
}

// Mailbox is one signed-in mailbox.
type Mailbox interface {
	Send(ctx context.Context, m Message) (Sent, error)
	// Replies are the messages that arrived since the cursor, and the new
	// cursor; an empty cursor starts from now.
	Replies(ctx context.Context, cursor string) ([]Incoming, string, error)
	Health(ctx context.Context) error
}

// Grant is a mailbox's sign-in: its address and the refresh token.
type Grant struct {
	Email        string
	RefreshToken string
}

// MailProvider signs mailboxes in and opens them: Gmail.
type MailProvider interface {
	Name() string
	AuthURL(state, redirectURI, loginHint string) string
	Exchange(ctx context.Context, code, redirectURI string) (Grant, error)
	Open(email, refreshToken string) Mailbox
}

// Warmup keeps a mailbox's reputation up: MailReach.
type Warmup interface {
	Name() string
	Register(ctx context.Context, email string) (string, error)
	Pause(ctx context.Context, id string) error
	Resume(ctx context.Context, id string) error
	Score(ctx context.Context, id string) (score float64, state string, err error)
}

// Registry holds the connectors the configuration switched on; every one
// may be nil.
type Registry struct {
	CRM         CRM
	CRMReadOnly bool
	// CRMWebhooks: a webhook secret is set, stage changes arrive.
	CRMWebhooks bool
	Enrichers   []Enricher
	Mail        MailProvider
	Warmup      Warmup
	// SecretKey: AEMAN_SALES_SECRET_KEY is set, mailbox tokens can be
	// sealed — without it no mailbox can be connected.
	SecretKey bool
	// Fake: the dev fakes stand in for every service (a local demo).
	Fake bool
}

// Enricher is the enricher of that name, else the first; nil when none.
func (r *Registry) Enricher(name string) Enricher {
	if r == nil {
		return nil
	}
	for _, e := range r.Enrichers {
		if name == "" || e.Name() == name {
			return e
		}
	}
	return nil
}

// Capabilities is what the UI and MCP may offer.
type Capabilities struct {
	CRM struct {
		Configured bool   `json:"configured"`
		Name       string `json:"name,omitempty"`
		ReadOnly   bool   `json:"read_only,omitempty"`
		Webhooks   bool   `json:"webhooks"`
	} `json:"crm"`
	Enrichers []string `json:"enrichers"`
	Mail      struct {
		Configured bool   `json:"configured"`
		Provider   string `json:"provider,omitempty"`
		// CanConnect: a mailbox may be signed in (the provider and the
		// secret key are both set).
		CanConnect bool   `json:"can_connect"`
		Why        string `json:"why,omitempty"`
	} `json:"mail"`
	Warmup struct {
		Configured bool   `json:"configured"`
		Name       string `json:"name,omitempty"`
	} `json:"warmup"`
	LinkedIn string `json:"linkedin"`
	Fake     bool   `json:"fake,omitempty"`
}

// Capabilities reports what is switched on.
func (r *Registry) Capabilities() Capabilities {
	var c Capabilities
	c.Enrichers = []string{}
	c.LinkedIn = "manual"
	if r == nil {
		c.Mail.Why = "no mailbox provider is configured"
		return c
	}
	c.Fake = r.Fake
	if r.CRM != nil && r.CRM.Configured() {
		c.CRM.Configured, c.CRM.Name, c.CRM.ReadOnly, c.CRM.Webhooks = true, "pipedrive", r.CRMReadOnly, r.CRMWebhooks
	}
	for _, e := range r.Enrichers {
		c.Enrichers = append(c.Enrichers, e.Name())
	}
	if r.Mail != nil {
		c.Mail.Configured, c.Mail.Provider = true, r.Mail.Name()
	}
	switch {
	case r.Mail == nil:
		c.Mail.Why = "no mailbox provider is configured: set AEMAN_GOOGLE_CLIENT_ID and AEMAN_GOOGLE_CLIENT_SECRET"
	case !r.SecretKey:
		c.Mail.Why = "AEMAN_SALES_SECRET_KEY is not set: mailbox tokens cannot be stored"
	default:
		c.Mail.CanConnect = true
	}
	if r.Warmup != nil {
		c.Warmup.Configured, c.Warmup.Name = true, r.Warmup.Name()
	}
	return c
}
