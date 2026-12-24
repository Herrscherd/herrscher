package host

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestForgetHostKeepsItsPinWhenTheStateCannotSave(t *testing.T) {
	var stateFails atomic.Bool
	st := state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(name string, data []byte, perm os.FileMode) error {
		if stateFails.Load() {
			return errStateWrite
		}
		return os.WriteFile(name, data, perm)
	})
	knownHosts := st.KnownHostsFile("build1")
	if err := os.MkdirAll(filepath.Dir(knownHosts), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(knownHosts, []byte("pin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := st.AddHost(fleet.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", KnownHosts: knownHosts}); err != nil {
		t.Fatal(err)
	}
	stateFails.Store(true)
	reg := hostRegistryAt(t, st, testRuntime(t))
	if _, err := runHostVerb(t, reg, "rm", map[string]string{paramName: "build1"}); !errors.Is(err, errStateWrite) {
		t.Fatalf("a removal the state cannot record must fail with the write error, got %v", err)
	}
	if _, err := os.Stat(knownHosts); err != nil {
		t.Fatalf("a host whose removal failed must keep its pin file, stat: %v", err)
	}
}
