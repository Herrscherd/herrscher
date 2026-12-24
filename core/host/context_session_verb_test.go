package host

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestContextVerbNamesAnUnknownSession(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)

	_, err := sizeSessionContext(context.Background(), store, sessions, "ghost")

	var notFound *NotFoundError
	if !errors.As(err, &notFound) || notFound.Kind != kindSession || notFound.Name != "ghost" {
		t.Fatalf("an unknown session must be reported as a missing session, got %v", err)
	}
}

func TestContextVerbNamesASessionWithoutALiveDriver(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "api", Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)

	_, err := sizeSessionContext(context.Background(), store, sessions, "api")

	var notFound *NotFoundError
	if !errors.As(err, &notFound) || notFound.Kind != liveSessionKind || notFound.Name != "api" {
		t.Fatalf("a stored session with no live driver must be reported as not live, got %v", err)
	}
}
