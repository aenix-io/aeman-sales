package store_test

import (
	"testing"

	"github.com/aenix-io/aeman-sales/internal/salestest"
)

func TestAnEmptyRemoteIsStartedWithDefaultSettings(t *testing.T) {
	f := salestest.New(t)
	if got := f.Store.Data().Settings.StaleDays; got != 14 {
		t.Fatalf("stale days = %d", got)
	}
	// A second server cloning the same remote reads the same repository.
	if salestest.OpenAt(t, f.Remote).Data().Settings.ResearchRules == "" {
		t.Fatal("the settings commit was not pushed")
	}
}
