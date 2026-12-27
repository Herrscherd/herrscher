package postureview

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func gatesOnlyBanyan(vendor string) error {
	if vendor == "banyan" {
		return nil
	}
	return approval.ErrNoChannel
}

func modesOver(t *testing.T, vendor string) Modes {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "w", Vendor: vendor}, nil); err != nil {
		t.Fatal(err)
	}
	return Modes{Store: store, Gates: gatesOnlyBanyan}
}

func TestPostureRefusesAGatedModeOnAnUnenforcedWorkerAndKeepsItsMode(t *testing.T) {
	modes := modesOver(t, "cypress")
	hooked := false
	hook := func(context.Context, string) string { hooked = true; return "" }

	err := modes.SetWorker(t.Context(), "w", "ask", hook)
	if _, ok := errors.AsType[*approval.UnheldModeError](err); !ok {
		t.Fatalf("posture ask on an unenforced vendor: got %v", err)
	}
	if sess, _ := modes.Store.FindSession("w"); sess.Approvals != "" || hooked {
		t.Fatalf("a refused posture must change nothing: approvals=%q hooked=%v", sess.Approvals, hooked)
	}
}

func TestPostureRefusesPlanOnAnUnenforcedWorker(t *testing.T) {
	modes := modesOver(t, "cypress")
	hook := func(context.Context, string) string { return "" }

	if _, ok := errors.AsType[*approval.UnheldModeError](modes.SetWorker(t.Context(), "w", "plan", hook)); !ok {
		t.Fatal("plan on an unenforced vendor must be refused with the localized refusal")
	}
}

func TestPostureAcceptsBypassOnAnUnenforcedWorkerWithoutHooking(t *testing.T) {
	modes := modesOver(t, "cypress")
	hooked := false
	hook := func(context.Context, string) string { hooked = true; return "" }

	if err := modes.SetWorker(t.Context(), "w", "bypass", hook); err != nil {
		t.Fatalf("posture bypass on an unenforced vendor: %v", err)
	}
	if sess, _ := modes.Store.FindSession("w"); sess.Approvals != "bypass" || hooked {
		t.Fatalf("bypass must be stored without writing a hook: approvals=%q hooked=%v", sess.Approvals, hooked)
	}
}

func TestPostureRefusesAnEnforcedWorkerWhoseHookFails(t *testing.T) {
	modes := modesOver(t, "banyan")
	hook := func(context.Context, string) string { return "hook refused" }

	err := modes.SetWorker(t.Context(), "w", "ask", hook)
	if refused, ok := errors.AsType[*approval.HookError](err); !ok || refused.Note != "hook refused" {
		t.Fatalf("a failed hook must refuse the posture with what the hook said: got %v", err)
	}
}

func TestPostureAcceptsAnEnforcedWorkerWhenTheHookWrites(t *testing.T) {
	modes := modesOver(t, "banyan")
	hook := func(context.Context, string) string { return "" }

	if err := modes.SetWorker(t.Context(), "w", "ask", hook); err != nil {
		t.Fatalf("posture ask on an enforced vendor: %v", err)
	}
}

func TestAPersonMayRunAnUngatedSessionInAnyModeButPlan(t *testing.T) {
	modes := modesOver(t, "cypress")
	if err := modes.SetSession("w", "ask"); err != nil {
		t.Fatalf("ask given by a person to an ungated session: %v", err)
	}
	if _, ok := errors.AsType[*approval.UnheldModeError](modes.SetSession("w", "plan")); !ok {
		t.Fatal("plan promises that nothing is written, so an ungated session must refuse it")
	}
	if sess, _ := modes.Store.FindSession("w"); sess.Approvals != "ask" {
		t.Fatalf("approvals = %q, want the refused plan to leave ask", sess.Approvals)
	}
}

func TestNoModeIsGivenToAnUnknownSessionNorUnderAnUnknownName(t *testing.T) {
	modes := modesOver(t, "banyan")
	if _, ok := errors.AsType[*roster.NotFoundError](modes.SetSession("nobody", "ask")); !ok {
		t.Fatal("a session nobody opened must be reported as not found")
	}
	if _, ok := errors.AsType[*approval.UnknownModeError](modes.SetSession("w", "maybe")); !ok {
		t.Fatal("an unknown mode must be refused by its name")
	}
}
