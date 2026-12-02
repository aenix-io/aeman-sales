package connectors_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aenix-io/aeman-sales/internal/connectors"
	"github.com/aenix-io/aeman-sales/internal/connectors/fake"
)

func TestCapabilities(t *testing.T) {
	var none *connectors.Registry
	c := none.Capabilities()
	if c.Mail.CanConnect || len(c.Enrichers) != 0 || c.LinkedIn != "manual" || c.CRM.Configured {
		t.Fatalf("nothing configured offers nothing: %+v", c)
	}
	hub := fake.NewHub()
	r := &connectors.Registry{Enrichers: []connectors.Enricher{fake.Enricher{}, fake.Enricher{Source: "clay"}}, Mail: fake.Mail{Hub: hub}}
	c = r.Capabilities()
	if c.Mail.CanConnect || !strings.Contains(c.Mail.Why, "AEMAN_SALES_SECRET_KEY") {
		t.Fatalf("a mailbox needs the secret key to be stored: %+v", c.Mail)
	}
	r.SecretKey, r.Warmup = true, fake.Warmup{Hub: hub}
	c = r.Capabilities()
	if !c.Mail.CanConnect || !c.Warmup.Configured || strings.Join(c.Enrichers, ",") != "apollo,clay" {
		t.Fatalf("%+v", c)
	}
	if r.Enricher("clay").Name() != "clay" || r.Enricher("").Name() != "apollo" || r.Enricher("zoominfo") != nil {
		t.Fatal("enricher lookup")
	}
}

func TestCallRedactsEverywhere(t *testing.T) {
	const secret = "top-s3cr3t/value"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte(`{"message":"echo top-s3cr3t%2Fvalue and top-s3cr3t/value"}`))
	}))
	defer srv.Close()
	err := connectors.Call(context.Background(), nil, connectors.Request{Service: "x", Method: "GET", URL: srv.URL + "/p/" + secret + "?k=" + secret, Secrets: []string{secret}}, nil)
	var ce *connectors.Error
	if !errors.As(err, &ce) || ce.Status != http.StatusTeapot {
		t.Fatalf("%v", err)
	}
	if strings.Contains(err.Error(), "s3cr3t") {
		t.Fatalf("the secret, plain or escaped, never shows: %v", err)
	}
}
