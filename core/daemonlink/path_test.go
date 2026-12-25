package daemonlink_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

func TestAnEmptyInstanceIDNamesNoSocket(t *testing.T) {
	layout := runtimetest.Layout(t)
	if command, events := daemonlink.CommandPath(layout, ""), daemonlink.EventsPath(layout, ""); command != "" || events != "" {
		t.Fatalf("paths of an empty id = %q and %q, want none", command, events)
	}
}

func TestTheCommandTargetIsTheOperatorSocketByDefault(t *testing.T) {
	t.Setenv(envx.CommandSocketVar, "")
	layout := runtimetest.Layout(t)
	if got, want := daemonlink.CommandTarget(layout, "inst"), daemonlink.CommandPath(layout, "inst"); got != want {
		t.Fatalf("CommandTarget = %q, want %q", got, want)
	}
}

func TestTheCommandTargetIsTheSocketTheEnvironmentNames(t *testing.T) {
	t.Setenv(envx.CommandSocketVar, " /tmp/herrscher-command-s1.sock ")
	if got := daemonlink.CommandTarget(runtimetest.Layout(t), "inst"); got != "/tmp/herrscher-command-s1.sock" {
		t.Fatalf("CommandTarget = %q, want the named path", got)
	}
}

func TestEachSessionHasItsOwnCommandSocket(t *testing.T) {
	layout := runtimetest.Layout(t)
	paths := map[string]string{
		"operator socket":              daemonlink.CommandPath(layout, "a"),
		"session revue":                daemonlink.SessionCommandPath(layout, "a", "revue"),
		"session release":              daemonlink.SessionCommandPath(layout, "a", "release"),
		"session revue of instance b":  daemonlink.SessionCommandPath(layout, "b", "revue"),
		"session of a long name":       daemonlink.SessionCommandPath(layout, "a", strings.Repeat("b", 64)),
		"session of another long name": daemonlink.SessionCommandPath(layout, "a", strings.Repeat("b", 63)+"c"),
	}
	owners := make(map[string]string)
	for owner, path := range paths {
		if other, taken := owners[path]; taken {
			t.Errorf("%s and %s share %q", owner, other, path)
		}
		owners[path] = owner
	}
}

func TestASessionSocketPathIsStable(t *testing.T) {
	layout := runtimetest.Layout(t)
	name := strings.Repeat("b", 64)
	if first, again := daemonlink.SessionCommandPath(layout, "a", name), daemonlink.SessionCommandPath(layout, "a", name); first != again {
		t.Fatalf("the path changed from %q to %q", first, again)
	}
}

func TestASessionSocketPathFoldsUnsafeNames(t *testing.T) {
	layout := runtimetest.Layout(t)
	got := daemonlink.SessionCommandPath(layout, "", "../../etc/passwd")
	if strings.ContainsAny(filepath.Base(got), `/\`) || strings.Contains(got, "..") {
		t.Fatalf("path %q keeps a separator or a traversal of the session name", got)
	}
}

func TestEverySocketPathFitsTheUnixLimit(t *testing.T) {
	layout := runtimetest.Layout(t)
	instance := strings.Repeat("i", 40)
	for _, path := range []string{
		daemonlink.CommandPath(layout, instance),
		daemonlink.EventsPath(layout, instance),
		daemonlink.SessionCommandPath(layout, instance, strings.Repeat("s", 80)),
	} {
		if len(path) > runtimedir.MaxUnixSocketPath {
			t.Errorf("socket %q is %d bytes, over the %d sun_path holds", path, len(path), runtimedir.MaxUnixSocketPath)
		}
	}
}
