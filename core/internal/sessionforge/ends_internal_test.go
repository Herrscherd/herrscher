package sessionforge

import (
	"slices"
	"strconv"
	"testing"
)

func TestHeldEndsBeyondTheLimitAreRefused(t *testing.T) {
	var ends heldEnds
	for i := range heldEndLimit {
		if !ends.hold("session-" + strconv.Itoa(i)) {
			t.Fatalf("end %d was refused under the limit %d", i, heldEndLimit)
		}
	}

	if ends.hold("one-more") {
		t.Fatal("an end beyond the limit was held")
	}
	if !ends.hold("session-0") {
		t.Fatal("a session already held at the limit was refused")
	}
	if held := ends.sorted(); len(held) != heldEndLimit {
		t.Fatalf("held %d ends, want the limit %d", len(held), heldEndLimit)
	}
}

func TestHeldEndsAreSortedAndForgotten(t *testing.T) {
	var ends heldEnds
	for _, name := range []string{"sess-c", "sess-b", "sess-a"} {
		ends.hold(name)
	}

	if got := ends.sorted(); !slices.Equal(got, []string{"sess-a", "sess-b", "sess-c"}) {
		t.Fatalf("held names = %v, want them sorted", got)
	}
	ends.forget("sess-b")
	if got := ends.sorted(); !slices.Equal(got, []string{"sess-a", "sess-c"}) {
		t.Fatalf("held names after forget = %v, want sess-b gone", got)
	}
}
