package supervisor

import (
	"context"
	"errors"
	"testing"
)

func TestDrainBridgesRefusesWhileContextIsLive(t *testing.T) {
	sup := New(context.Background(), Needs{Bin: "herrscher", Layout: testLayout(t)})

	if err := sup.DrainBridges(); !errors.Is(err, ErrDrainBeforeCancel) {
		t.Fatalf("DrainBridges on a live context = %v, want ErrDrainBeforeCancel", err)
	}
}
