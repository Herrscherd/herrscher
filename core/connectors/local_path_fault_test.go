package connectors

import (
	"errors"
	"testing"
)

func TestLocalPathFaultsAreClosedReasonsNotEnglish(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want Reason
	}{
		{name: "control", raw: "report\x07.md", want: ReasonPathControl},
		{name: "invisible", raw: "report\u200b.md", want: ReasonPathInvisible},
		{name: "not utf-8", raw: "report\xff.md", want: ReasonPathNotUTF8},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := Service{}.checkLocal(Operator(), tc.raw)
			fault, found := errors.AsType[*InvalidLocalPathError](err)
			if !found {
				t.Fatalf("checkLocal(%q) = %v, want an InvalidLocalPathError", tc.raw, err)
			}
			if fault.Reason != tc.want {
				t.Fatalf("Reason = %q, want %q", fault.Reason, tc.want)
			}
			entry := withReason(Entry{Outcome: OutcomeRefused}, err, ReasonRefused)
			if entry.Reason != tc.want || entry.Cause != "" {
				t.Fatalf("entry = reason %q cause %q, want reason %q and no English cause", entry.Reason, entry.Cause, tc.want)
			}
		})
	}
}
