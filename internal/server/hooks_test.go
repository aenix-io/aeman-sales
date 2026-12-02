package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aenix-io/aeman-sales/internal/salestest"
	"github.com/aenix-io/aeman-sales/internal/server"
	"github.com/aenix-io/aeman-sales/internal/store"
	model "github.com/aenix-io/aeman-sales/pkg/sales"
)

func TestPipedriveHook(t *testing.T) {
	f := salestest.New(t)
	c := model.Company{ID: "c1", Name: "Acme", Segment: model.SegmentDream100, Pipedrive: &model.PipedriveLink{DealID: 7, StageID: 99}}
	if err := f.Store.Apply("tim", "seed", store.Change{Companies: []model.Company{c}}); err != nil {
		t.Fatal(err)
	}
	post := func(srv *httptest.Server, user, pass string) int {
		req, _ := http.NewRequest("POST", srv.URL+"/hooks/pipedrive", strings.NewReader(`{"meta":{"action":"change","entity":"deal"},"data":{"id":7,"stage_id":101,"status":"open"},"previous":{"stage_id":99}}`))
		if user != "" {
			req.SetBasicAuth(user, pass)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	off := httptest.NewServer(server.New(server.Config{RepoURL: dataRepo, Secret: secret}, f.Svc).Handler())
	defer off.Close()
	if code := post(off, "pd", "x"); code != http.StatusNotFound {
		t.Fatalf("without a password the route is off: %d", code)
	}
	on := httptest.NewServer(server.New(server.Config{RepoURL: dataRepo, Secret: secret, HookUser: "pd", HookPassword: "hook-s3cret"}, f.Svc).Handler())
	defer on.Close()
	if code := post(on, "", ""); code != http.StatusUnauthorized {
		t.Fatalf("no credentials: %d", code)
	}
	if code := post(on, "pd", "wrong"); code != http.StatusUnauthorized {
		t.Fatalf("wrong credentials: %d", code)
	}
	if code := post(on, "pd", "hook-s3cret"); code != http.StatusOK {
		t.Fatalf("%d", code)
	}
	if got := f.Store.Data().Companies[0].Pipedrive; got.StageID != 101 {
		t.Fatalf("the stage change is recorded: %+v", got)
	}
}
