package main

import (
	"testing"

	calendar "github.com/Herrscherd/herrscher-calendar"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestCalendarLinkAndUnlinkDeclareAnAdminAccessOnTheConnection(t *testing.T) {
	want := contracts.Access{Resource: contracts.ResourceConnection, Level: contracts.LevelAdmin}
	for _, name := range []string{"link", "unlink"} {
		spec, ok := operationNamed(calendar.Connector(), name)
		if !ok {
			t.Fatalf("calendar declares no %q operation", name)
		}
		if got := spec.Access(); got != want {
			t.Errorf("calendar %q declares %+v, want %+v", name, got, want)
		}
	}
}

func TestEveryCalendarOperationDeclaresAValidAccess(t *testing.T) {
	for _, spec := range calendar.Connector().Operations() {
		if !spec.Access().Valid() {
			t.Errorf("calendar %q declares access %+v, want a resource and a level", spec.Name, spec.Access())
		}
	}
}

func operationNamed(connector *contracts.Connector, name string) (contracts.OperationSpec, bool) {
	for _, spec := range connector.Operations() {
		if spec.Name == name {
			return spec, true
		}
	}
	return contracts.OperationSpec{}, false
}
