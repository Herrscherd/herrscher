package coordination

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAMissingSessionIsNamedByTheRoleItWasAskedFor(t *testing.T) {
	for role, want := range map[string]contracts.Code{
		roleSession: contracts.CodeSessionNotFound,
		roleLead:    contracts.CodeEntityNotFound,
		roleParent:  contracts.CodeEntityNotFound,
	} {
		t.Run(role, func(t *testing.T) {
			notice := (&missingSessionError{Role: role, Name: "ghost"}).Notice()
			if notice.Code != want {
				t.Fatalf("code = %v, want %v", notice.Code, want)
			}
		})
	}
}

func TestAnUnknownWorkerIsAnUnknownEntity(t *testing.T) {
	if got := (&unknownWorkerError{Name: "ghost"}).Notice().Code; got != contracts.CodeEntityUnknown {
		t.Fatalf("code = %v, want %v", got, contracts.CodeEntityUnknown)
	}
}

func TestAnErrorThatIsNotThereSaysSo(t *testing.T) {
	for name, err := range map[string]error{
		"orphaned session": (*OrphanedSessionError)(nil),
		"seed timed out":   (*seedTimedOutError)(nil),
		"orphan report":    (*OrphanReportError)(nil),
	} {
		t.Run(name, func(t *testing.T) {
			if got := err.Error(); got != nilErrorText {
				t.Fatalf("a nil error reads %q, want %q", got, nilErrorText)
			}
			if errors.Is(err, errUnreadableRoles) {
				t.Fatal("a nil error has no cause")
			}
		})
	}
}
