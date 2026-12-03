package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5"

	"github.com/aenix-io/aeman/pkg/gitstore"

	"github.com/aenix-io/aemarket/internal/salestest"
	"github.com/aenix-io/aemarket/internal/store"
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

// A clone that failed half-way (a crash, a remote whose HEAD names a missing
// branch) leaves an unborn repository behind; the next start clones anyway
// instead of refusing with "repository already exists".
func TestALeftoverUnbornCloneDoesNotBlockTheNextStart(t *testing.T) {
	f := salestest.New(t)
	dir := filepath.Join(t.TempDir(), "clone")
	if _, err := git.PlainInit(dir, true); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), dir, f.Remote,
		gitstore.Options{Committer: gitstore.Identity{Name: "t", Email: "t@test"}}, nil)
	if err != nil {
		t.Fatalf("open over a leftover clone: %v", err)
	}
	if st.Data().Settings.StaleDays != 14 {
		t.Fatal("the remote's settings were not read")
	}
}

// A local bare repository works without the git programs on PATH: the image
// has none.
func TestALocalRepositoryNeedsNoGitProgram(t *testing.T) {
	t.Setenv("PATH", "")
	f := salestest.New(t)
	if salestest.OpenAt(t, f.Remote).Data().Settings.StaleDays != 14 {
		t.Fatal("the second clone did not read the pushed settings")
	}
}
