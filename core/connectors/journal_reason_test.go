package connectors

import (
	"errors"
	"fmt"
	"testing"
)

func TestAnOperatorOnlyRefusalRecordsItsCodeAndNoEnglishCause(t *testing.T) {
	entry := withReason(Entry{Outcome: OutcomeRefused}, fmt.Errorf("drive: %w", ErrOperatorOnly), ReasonRefused)
	if entry.Reason != ReasonOperatorOnly || entry.Cause != "" {
		t.Fatalf("entry = %+v, want the operator-only code and no cause", entry)
	}
}

func TestAParameterKeptForTheOperatorRecordsItsOwnCodeAndNoEnglishCause(t *testing.T) {
	entry := withReason(Entry{Outcome: OutcomeRefused}, fmt.Errorf("--author: %w", ErrOperatorOnlyParam), ReasonRefused)
	if entry.Reason != ReasonOperatorOnlyParam || entry.Cause != "" {
		t.Fatalf("entry = %+v, want the operator-only parameter code and no cause", entry)
	}
}

func TestAnUnnamedFailureRecordsItsFallbackCodeAndItsCauseApart(t *testing.T) {
	cause := errors.New("disk full")
	entry := withReason(Entry{Outcome: OutcomeFailed}, cause, ReasonFailed)
	if entry.Reason != ReasonFailed || entry.Cause != "disk full" {
		t.Fatalf("entry = %+v, want the failed code and the cause kept apart", entry)
	}
}

func TestAJournalFullRefusalRecordsItsCodeAndNoEnglishCause(t *testing.T) {
	entry := withReason(Entry{Outcome: OutcomeRefused}, ErrJournalFull, ReasonRefused)
	if entry.Reason != ReasonJournalFull || entry.Cause != "" {
		t.Fatalf("entry = %+v, want the journal-full code and no cause", entry)
	}
}
