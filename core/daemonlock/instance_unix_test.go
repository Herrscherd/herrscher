//go:build unix

package daemonlock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

func privateLayout(t *testing.T) runtimedir.Layout {
	t.Helper()
	layout, err := runtimedir.At(filepath.Join(t.TempDir(), "run"))
	if err != nil {
		t.Fatal(err)
	}
	return layout
}

func TestInstanceRefusesASecondDaemonUntilTheFirstReleasesIt(t *testing.T) {
	layout := privateLayout(t)
	release, err := Instance(layout, "work")
	if err != nil {
		t.Fatalf("Instance = %v", err)
	}
	_, err = Instance(layout, "work")
	if held, ok := errors.AsType[*InstanceHeldError](err); !ok || held.Lock != layout.Lock("work") {
		t.Fatalf("second Instance = %v, want an InstanceHeldError that names %s", err, layout.Lock("work"))
	}
	other, err := Instance(layout, "home")
	if err != nil {
		t.Fatalf("Instance of another name = %v", err)
	}
	other()
	release()
	again, err := Instance(layout, "work")
	if err != nil {
		t.Fatalf("Instance once released = %v", err)
	}
	again()
}

func TestInstanceRefusesASymlinkAtItsLock(t *testing.T) {
	layout := privateLayout(t)
	if _, err := layout.Private(); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, layout.Lock("work")); err != nil {
		t.Fatal(err)
	}
	_, err := Instance(layout, "work")
	if _, ok := errors.AsType[*UnusableError](err); !ok || !errors.Is(err, filelock.ErrSymlink) {
		t.Fatalf("Instance over a symlink = %v, want an UnusableError caused by the symlink", err)
	}
	if content, readErr := os.ReadFile(victim); readErr != nil || string(content) != "keep" {
		t.Fatalf("the symlink target was touched: %q, %v", content, readErr)
	}
}

func TestInstanceRefusesARuntimeDirectoryOpenToOthers(t *testing.T) {
	layout := privateLayout(t)
	if err := os.Mkdir(layout.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(layout.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Instance(layout, "work")
	if unsafe, ok := errors.AsType[*runtimedir.UnsafeError](err); !ok || unsafe.Kind != runtimedir.KindOpenAccess {
		t.Fatalf("Instance in an open directory = %v, want it refused", err)
	}
}
