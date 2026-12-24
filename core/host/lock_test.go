package host

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func TestLockStateRefusesASecondDaemon(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state.json")
	release, err := LockState(clitext.NewMessages(), state)
	if err != nil {
		t.Fatalf("first LockState: %v", err)
	}
	defer release()

	if _, err := LockState(clitext.NewMessages(), state); err == nil {
		t.Fatal("second LockState succeeded; two daemons would serve the same state")
	} else if !strings.Contains(err.Error(), state) {
		t.Errorf("error = %q, want it to name the state file being contended", err)
	}
}

func TestLockStateNamesTheHoldingProcess(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state.json")
	release, err := LockState(clitext.NewMessages(), state)
	if err != nil {
		t.Fatalf("LockState: %v", err)
	}
	defer release()

	_, err = LockState(clitext.NewMessages(), state)
	if err == nil {
		t.Fatal("second LockState succeeded")
	}
	if want := "pid " + strconv.Itoa(os.Getpid()); !strings.Contains(err.Error(), want) {
		t.Errorf("error = %q, want it to contain %q", err, want)
	}
}

func TestReleasedLockCanBeRetaken(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state.json")
	release, err := LockState(clitext.NewMessages(), state)
	if err != nil {
		t.Fatalf("LockState: %v", err)
	}
	release()

	release2, err := LockState(clitext.NewMessages(), state)
	if err != nil {
		t.Fatalf("LockState after release: %v", err)
	}
	release2()
}

func TestLockStateCreatesTheStateDirectory(t *testing.T) {
	state := filepath.Join(t.TempDir(), "fresh", "state.json")
	release, err := LockState(clitext.NewMessages(), state)
	if err != nil {
		t.Fatalf("LockState in a missing directory: %v", err)
	}
	defer release()
	if _, err := os.Stat(StateLockPath(state)); err != nil {
		t.Fatalf("lock file not created: %v", err)
	}
}

func TestStateLockSitsBesideTheStateFile(t *testing.T) {
	got := StateLockPath(filepath.Join(string(filepath.Separator), "var", "lib", "herrscher", "state.json"))
	want := filepath.Join(string(filepath.Separator), "var", "lib", "herrscher", ".state.json.lock")
	if got != want {
		t.Errorf("StateLockPath = %q, want %q", got, want)
	}
}

func TestCacheUpdateHoldsOffASecondWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), discoveryCacheName)
	entered := make(chan struct{})
	release := make(chan struct{})
	first := make(chan error, 1)
	go func() {
		first <- atomicfile.Update(t.Context(), path, cacheFileMode, func([]byte) ([]byte, error) {
			close(entered)
			<-release
			return []byte("{}\n"), nil
		})
	}()
	<-entered
	second := make(chan error, 1)
	go func() {
		second <- persistRefreshed(t.Context(), clitext.NewMessages(), path, emptyDiscoveryCache(), nil)
	}()
	select {
	case err := <-second:
		t.Fatalf("second writer returned while the first held the cache lock: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatalf("first writer: %v", err)
	}
	if err := <-second; err != nil {
		t.Fatalf("second writer after release: %v", err)
	}
}
