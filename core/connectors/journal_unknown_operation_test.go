package connectors

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAnUndeclaredOperationIsJournaledWithItsCodeAndNotItsName(t *testing.T) {
	const forged = "ls\nforged line"
	_, service := fakeService(t, keyedInstance("r2"))
	_, err := service.Run(t.Context(), Operator(), Request{Operation: forged, Target: "r2"})
	if !errors.Is(err, contracts.ErrUnknownOperation) {
		t.Fatalf("Run err = %v, want the unknown operation", err)
	}
	log, err := service.Log(Filter{}, 0)
	if err != nil || len(log.Entries) != 1 {
		t.Fatalf("journal = %+v, %v, want one entry", log.Entries, err)
	}
	entry := log.Entries[0]
	if entry.Reason != ReasonUnknownOperation || entry.Op != "" || entry.Cause != "" {
		t.Fatalf("entry = %+v, want the unknown operation code, no operation name and no cause", entry)
	}
	if strings.Contains(fmt.Sprintf("%+v", entry), "forged") {
		t.Fatalf("entry = %+v holds the name of the undeclared operation", entry)
	}
}
