package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aenix-io/aeman-sales/internal/api"
	"github.com/aenix-io/aeman-sales/internal/salestest"
	"github.com/aenix-io/aeman-sales/internal/service"
)

func serve(t *testing.T, f *salestest.Fixture, v service.Visitor) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	api.NewHandler(f.Svc, func(*http.Request) (service.Visitor, error) { return v, nil }).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, srv *httptest.Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, srv.URL+path, rd)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestHTTPRightsAndShapes(t *testing.T) {
	f := salestest.New(t)
	writer := serve(t, f, service.Visitor{Login: "tim", CanRead: true, CanWrite: true})
	code, co := call(t, writer, "POST", "/api/x/sales/companies", map[string]any{"name": "Acme", "segment": "dream100"})
	if code != http.StatusCreated || co["id"] == "" {
		t.Fatalf("create: %d %v", code, co)
	}
	code, out := call(t, writer, "POST", "/api/x/sales/companies", map[string]any{"name": "X", "segmnt": "typo"})
	if code != http.StatusBadRequest || out["code"] != "badJSON" {
		t.Fatalf("an unknown field is refused, not ignored: %d %v", code, out)
	}
	code, st := call(t, writer, "GET", "/api/x/sales/state", nil)
	if st["signals"] == nil || st["events"] == nil || st["touches"] == nil {
		t.Fatalf("empty lists come as [], never null: %v", st)
	}
	if code != http.StatusOK || st["me"] != "tim" || st["can_write"] != true || st["today"] == nil {
		t.Fatalf("state: %d %v", code, st)
	}
	code, prog := call(t, writer, "GET", "/api/x/sales/progress?segment=dream100&weeks=4", nil)
	if code != http.StatusOK || len(prog["weeks"].([]any)) != 4 {
		t.Fatalf("progress: %d %v", code, prog)
	}
	if code, _ := call(t, writer, "GET", "/api/x/sales/progress?segment=vip", nil); code != http.StatusBadRequest {
		t.Fatalf("an unknown segment: %d", code)
	}
	if code, _ := call(t, writer, "GET", "/api/x/sales/nope", nil); code != http.StatusNotFound {
		t.Fatalf("unknown route: %d", code)
	}

	reader := serve(t, f, service.Visitor{Login: "ro", CanRead: true})
	if code, _ := call(t, reader, "GET", "/api/x/sales/state", nil); code != http.StatusOK {
		t.Fatalf("a reader reads: %d", code)
	}
	if code, out := call(t, reader, "POST", "/api/x/sales/touches", map[string]any{"kind": "like", "company_id": co["id"]}); code != http.StatusForbidden || out["code"] != "readOnly" {
		t.Fatalf("a reader cannot write: %d %v", code, out)
	}
	stranger := serve(t, f, service.Visitor{Login: "x"})
	if code, out := call(t, stranger, "GET", "/api/x/sales/state", nil); code != http.StatusForbidden || out["code"] != "noSalesAccess" {
		t.Fatalf("no access: %d %v", code, out)
	}
}
