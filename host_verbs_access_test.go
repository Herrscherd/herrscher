package main

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func hostVerbReadPaths() []string {
	return []string{"setup check", "connect status", "plugin list"}
}

func hostVerbAdminPaths() []string {
	return []string{"plugin add", "plugin rm"}
}

func TestHostVerbsDeclareReadsOrAccess(t *testing.T) {
	verbs, err := hostVerbs()
	if err != nil {
		t.Fatalf("hostVerbs: %v", err)
	}
	mounted := make(map[string]bool, len(verbs))
	for _, cmd := range verbs {
		path := strings.Join(cmd.Path, " ")
		mounted[path] = true
		switch {
		case slices.Contains(hostVerbReadPaths(), path):
			checkHostVerbRead(t, path, cmd)
		case slices.Contains(hostVerbAdminPaths(), path):
			checkHostVerbAdmin(t, path, cmd)
		default:
			t.Errorf("%q: native host verb not classified, declare Reads() or Access", path)
		}
	}
	for _, path := range slices.Concat(hostVerbReadPaths(), hostVerbAdminPaths()) {
		if !mounted[path] {
			t.Errorf("%q is listed but hostVerbs() does not mount it", path)
		}
	}
}

func checkHostVerbRead(t *testing.T, path string, cmd contracts.Cmd) {
	t.Helper()
	if !cmd.ReadOnly {
		t.Errorf("%q: a read must declare Reads()", path)
	}
	if cmd.Access != (contracts.Access{}) {
		t.Errorf("%q: a read must not declare Access, got %+v", path, cmd.Access)
	}
}

func checkHostVerbAdmin(t *testing.T, path string, cmd contracts.Cmd) {
	t.Helper()
	if cmd.ReadOnly {
		t.Errorf("%q: a write must not declare Reads()", path)
	}
	if cmd.Access.Resource != "plugin" || cmd.Access.Level != contracts.LevelAdmin {
		t.Errorf("%q: access = %+v, want plugin admin", path, cmd.Access)
	}
}
