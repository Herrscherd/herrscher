package connectors

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAPathIsExposedOnlyInsideTheFolders(t *testing.T) {
	instance := Instance{Name: "gdrive", Folders: []string{"Neublox", "Karamon/docs"}}
	cases := map[string]bool{
		"Neublox":           true,
		"Neublox/a.md":      true,
		"Karamon/docs/x":    true,
		"Karamon":           false,
		"NeubloxOther/a.md": false,
		"Private/a.md":      false,
	}
	for raw, want := range cases {
		path, err := contracts.ParseScopedPath(raw)
		if err != nil {
			t.Fatalf("ParseScopedPath(%q): %v", raw, err)
		}
		if exposed, err := instance.Exposes(path); err != nil || exposed != want {
			t.Errorf("Exposes(%q) = %v, %v, want %v", raw, exposed, err, want)
		}
	}
	anywhere, err := contracts.ParseScopedPath("any/where")
	if err != nil {
		t.Fatal(err)
	}
	if exposed, err := (Instance{Name: "bucket"}).Exposes(anywhere); err != nil || !exposed {
		t.Fatalf("an instance with no folder exposes everything, got %v, %v", exposed, err)
	}
}

func TestAnAgentTheInstanceDoesNotNameHoldsTheDefault(t *testing.T) {
	instance := Instance{Name: "gdrive", Default: AccessRead}.WithAccess("writer", AccessWrite).WithAccess("banned", AccessNone)
	cases := map[string]Access{"writer": AccessWrite, "banned": AccessNone, "other": AccessRead, "": AccessRead}
	for agent, want := range cases {
		if got := instance.AccessOf(agent); got != want {
			t.Errorf("AccessOf(%q) = %s, want %s", agent, got, want)
		}
	}
	instance = instance.WithAccess(AllAgents, AccessNone)
	if got := instance.AccessOf("other"); got != AccessNone {
		t.Fatalf("granting * sets the default, got %s", got)
	}
	if !AccessWrite.Allows(AccessRead) || AccessRead.Allows(AccessWrite) || AccessNone.Allows(AccessRead) {
		t.Fatal("write covers read, read does not cover write, none covers nothing")
	}
}
