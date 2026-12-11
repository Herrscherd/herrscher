package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/declaration"
)

func TestAccountArgsRefuseAnUnknownVendor(t *testing.T) {
	if _, _, err := accountArgs(testMessages(), []string{"remove", "victim", "perso"}); err == nil {
		t.Fatal("accountArgs accepted an unknown vendor")
	}
	vendor, name, err := accountArgs(testMessages(), []string{"remove", profileKind(t), "perso"})
	if err != nil || vendor != profileKind(t) || name != "perso" {
		t.Fatalf("accountArgs(perso) = %q %q %v", vendor, name, err)
	}
}

func TestRefuseProfileInUseNamesTheSessions(t *testing.T) {
	if err := refuseProfileInUse(testMessages(), profileKind(t), "perso", nil); err != nil {
		t.Fatalf("unused profile refused: %v", err)
	}
	err := refuseProfileInUse(testMessages(), profileKind(t), "perso", []string{"alpha", "beta"})
	if !errors.Is(err, accounts.ErrInUse) {
		t.Fatalf("err = %v, want ErrInUse", err)
	}
	if !strings.Contains(err.Error(), "alpha, beta") {
		t.Fatalf("refusal does not name the sessions: %v", err)
	}
}

func TestWarnResumingNamesTheSessionsAndTheWayOut(t *testing.T) {
	var quiet bytes.Buffer
	if err := warnResuming(testMessages(), profileKind(t), nil, &quiet); err != nil || quiet.Len() != 0 {
		t.Fatalf("no resuming session: output %q err %v, want silence", quiet.String(), err)
	}
	var loud bytes.Buffer
	if err := warnResuming(testMessages(), profileKind(t), []string{"alpha"}, &loud); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1 session", "alpha", "set-account"} {
		if !strings.Contains(loud.String(), want) {
			t.Fatalf("warning %q lacks %q", loud.String(), want)
		}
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
