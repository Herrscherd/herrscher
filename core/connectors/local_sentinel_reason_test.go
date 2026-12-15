package connectors

import (
	"errors"
	"fmt"
	"testing"
)

func TestEveryKnownLocalSentinelIsAClosedReasonWithoutCause(t *testing.T) {
	cases := []struct {
		sentinel error
		want     Reason
	}{
		{ErrLocalSymlink, ReasonLocalSymlink},
		{ErrLocalShortName, ReasonLocalShortName},
		{ErrLocalPathProtected, ReasonLocalPathProtected},
		{ErrLocalPathOutside, ReasonLocalPathOutside},
	}
	for _, tc := range cases {
		t.Run(string(tc.want), func(t *testing.T) {
			entry := withReason(Entry{}, fmt.Errorf("write notes: %w", tc.sentinel), ReasonFailed)
			if entry.Reason != tc.want || entry.Cause != "" {
				t.Fatalf("entry = %+v, want reason %q and no cause", entry, tc.want)
			}
		})
	}
}

func TestAnUnclassifiedErrorKeepsItsRawCause(t *testing.T) {
	entry := withReason(Entry{}, errors.New("disk full"), ReasonFailed)
	if entry.Reason != ReasonFailed || entry.Cause != "disk full" {
		t.Fatalf("entry = %+v, want the fallback reason and the raw cause", entry)
	}
}
