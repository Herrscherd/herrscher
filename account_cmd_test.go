package main

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/declaration"
)

func TestAccountArgsRefuseAnUnknownVendor(t *testing.T) {
	if _, _, err := accountArgs(testMessages(), []string{"victim", "perso"}); err == nil {
		t.Fatal("accountArgs accepted an unknown vendor")
	}
	vendor, name, err := accountArgs(testMessages(), []string{profileKind(t), "perso"})
	if err != nil || vendor != profileKind(t) || name != "perso" {
		t.Fatalf("accountArgs(perso) = %q %q %v", vendor, name, err)
	}
}

func profileKind(t *testing.T) string {
	t.Helper()
	kinds := declaration.ProfileKinds()
	if len(kinds) == 0 {
		t.Fatal("no installed backend keeps account profiles")
	}
	return kinds[0]
}
