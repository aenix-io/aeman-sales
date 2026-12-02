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

func callList(t *testing.T, srv *httptest.Server, path string) (int, []any) {
	t.Helper()
	resp, err := http.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out []any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestHTTPv2Routes(t *testing.T) {
	f := salestest.New(t)
	w := serve(t, f, service.Visitor{Login: "tim", CanRead: true, CanWrite: true})
	_, co := call(t, w, "POST", "/api/x/sales/companies", map[string]any{"name": "Acme", "employees": 1200})
	_, p := call(t, w, "POST", "/api/x/sales/people", map[string]any{"name": "Ada", "segment": "community", "seniority": "vp"})
	code, st := call(t, w, "GET", "/api/x/sales/state", nil)
	if code != http.StatusOK || st["actions"] == nil || st["content"] == nil || st["feedback"] == nil {
		t.Fatalf("state carries actions, content and feedback: %v", st)
	}
	if code, h := callList(t, w, "/api/x/sales/history?company_id="+co["id"].(string)+"&weeks=6"); code != http.StatusOK || len(h) != 6 {
		t.Fatalf("history: %d %v", code, h)
	}
	if code, _ := call(t, w, "GET", "/api/x/sales/history", nil); code != http.StatusBadRequest {
		t.Fatalf("history of nobody: %d", code)
	}
	code, piece := call(t, w, "POST", "/api/x/sales/content", map[string]any{"title": "For Ada", "kind": "post", "person_ids": []string{p["id"].(string)}})
	if code != http.StatusCreated {
		t.Fatalf("content: %d %v", code, piece)
	}
	if code, _ := call(t, w, "PATCH", "/api/x/sales/content/"+piece["id"].(string), map[string]any{"published_at": "2026-11-30"}); code != http.StatusOK {
		t.Fatalf("publish: %d", code)
	}
	if code, list := callList(t, w, "/api/x/sales/content?target="+p["id"].(string)); code != http.StatusOK || len(list) != 1 {
		t.Fatalf("content for Ada: %v", list)
	}
	code, fb := call(t, w, "POST", "/api/x/sales/feedback", map[string]any{"element": "actions.group.engage", "route": "/x/sales/", "label": "Like or comment", "text": "Too many"})
	if code != http.StatusCreated || fb["status"] != "open" {
		t.Fatalf("feedback: %d %v", code, fb)
	}
	id := fb["id"].(string)
	if code, out := call(t, w, "POST", "/api/x/sales/feedback/"+id+"/replies", map[string]any{"text": "Capped at ten now"}); code != http.StatusOK || len(out["replies"].([]any)) != 1 {
		t.Fatalf("reply: %d %v", code, out)
	}
	if code, out := call(t, w, "PATCH", "/api/x/sales/feedback/"+id, map[string]any{"status": "done"}); code != http.StatusOK || out["status"] != "done" {
		t.Fatalf("close: %d %v", code, out)
	}
	if code, list := callList(t, w, "/api/x/sales/feedback?status=open"); code != http.StatusOK || len(list) != 0 {
		t.Fatalf("open: %v", list)
	}
	if code, _ := call(t, w, "DELETE", "/api/x/sales/content/"+piece["id"].(string), nil); code != http.StatusNoContent {
		t.Fatalf("delete content: %d", code)
	}
	r := serve(t, f, service.Visitor{Login: "ro", CanRead: true})
	if code, _ := call(t, r, "POST", "/api/x/sales/feedback", map[string]any{"element": "x", "text": "y"}); code != http.StatusForbidden {
		t.Fatalf("a reader leaves no comment: %d", code)
	}
}
