package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func withPrincipal(principal authz.Principal) context.Context {
	return context.WithValue(context.Background(), corePrincipalKey{}, principal)
}

func nightlyBy(t *testing.T, st *state.State, principal string) {
	t.Helper()
	input := contracts.Input{Args: map[string]string{paramName: "nightly", paramSession: "lead", "task": "build", "every": "1h"}}
	if _, err := addSchedule(withPrincipal(authz.Principal{ID: principal}), clitext.NewMessages(), i18n.English, st, nil, input, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func nightlyNamed(st *state.State, name string) (string, bool) {
	for _, sched := range st.SnapshotSchedules() {
		if sched.Name == name {
			return sched.CreatedBy, true
		}
	}
	return "", false
}

func TestAScheduleRecordsItsCreator(t *testing.T) {
	st := governedMemoryState(t)
	nightlyBy(t, st, "chat:1")
	if creator, _ := nightlyNamed(st, "nightly"); creator != "sam" {
		t.Fatalf("CreatedBy = %q, want sam", creator)
	}
}

func TestAReadOnlyMemberCannotRemoveASchedule(t *testing.T) {
	st := governedMemoryState(t)
	nightlyBy(t, st, "chat:1")
	verb := scheduleRmVerb(clitext.NewMessages(), englishLanguage(), st)
	_, err := verb.Run(withPrincipal(authz.Principal{ID: "chat:2"}), contracts.Input{Args: map[string]string{paramName: "nightly"}})
	if !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire member removed a schedule: err = %v, want errProjectRoleTooLow", err)
	}
	if _, still := nightlyNamed(st, "nightly"); !still {
		t.Fatal("the refused removal deleted the schedule")
	}
}

func TestAReadOnlyMemberCannotPauseOrRunASchedule(t *testing.T) {
	st := governedMemoryState(t)
	nightlyBy(t, st, "chat:1")
	ctx := withPrincipal(authz.Principal{ID: "chat:2"})
	input := contracts.Input{Args: map[string]string{paramName: "nightly"}}
	pause := schedulePauseVerb(newHostMessages(), clitext.NewMessages(), englishLanguage(), st, "pause", true, clitext.CmdHelpSchedulePause)
	if _, err := pause.Run(ctx, input); !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire member paused a schedule: err = %v, want errProjectRoleTooLow", err)
	}
	run := scheduleRunVerb(clitext.NewMessages(), englishLanguage(), st, nil)
	if _, err := run.Run(ctx, input); !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire member fired a schedule: err = %v, want errProjectRoleTooLow", err)
	}
}

func TestAWriterCanRemoveASchedule(t *testing.T) {
	st := governedMemoryState(t)
	nightlyBy(t, st, "chat:1")
	if err := st.SetProjectMemberRole("shop", "lea", state.ProjectRoleWrite, "sam", time.Now()); err != nil {
		t.Fatal(err)
	}
	verb := scheduleRmVerb(clitext.NewMessages(), englishLanguage(), st)
	if _, err := verb.Run(withPrincipal(authz.Principal{ID: "chat:2"}), contracts.Input{Args: map[string]string{paramName: "nightly"}}); err != nil {
		t.Fatalf("an ecrire member could not remove the schedule: %v", err)
	}
}

func englishLanguage() languageSource {
	return languageSource(func() i18n.Language { return i18n.English })
}
