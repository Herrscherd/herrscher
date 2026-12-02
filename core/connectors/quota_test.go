package connectors

import (
	"maps"
	"testing"
)

func TestTreeRootsFollowEachChainToItsTop(t *testing.T) {
	roots := TreeRoots(map[string]string{"lead": "", "worker": "lead", "helper": "worker", "orphan": "gone", "alone": ""})
	want := map[string]string{"lead": "lead", "worker": "lead", "helper": "lead", "orphan": "gone", "alone": "alone"}
	if !maps.Equal(roots, want) {
		t.Fatalf("roots = %v, want %v", roots, want)
	}
}

func TestAParentCycleIsOneTreeUnderItsFirstMember(t *testing.T) {
	roots := TreeRoots(map[string]string{"b": "c", "c": "a", "a": "b", "under": "c", "deeper": "under"})
	for _, session := range []string{"a", "b", "c", "under", "deeper"} {
		if roots[session] != "a" {
			t.Fatalf("roots = %v, want every member and descendant under a", roots)
		}
	}
	for range 20 {
		if again := TreeRoots(map[string]string{"b": "c", "c": "a", "a": "b", "under": "c", "deeper": "under"}); !maps.Equal(again, roots) {
			t.Fatalf("roots changed between runs: %v then %v", roots, again)
		}
	}
}

func TestASelfParentIsItsOwnTree(t *testing.T) {
	if roots := TreeRoots(map[string]string{"loop": "loop"}); roots["loop"] != "loop" {
		t.Fatalf("roots = %v", roots)
	}
}

func TestTheSessionsOfAGoneParentStayOneTree(t *testing.T) {
	roots := TreeRoots(map[string]string{"worker-a": "closed", "worker-b": "closed", "helper": "worker-b"})
	for _, session := range []string{"worker-a", "worker-b", "helper"} {
		if roots[session] != "closed" {
			t.Fatalf("roots = %v, want every session under the gone parent closed", roots)
		}
	}
}
