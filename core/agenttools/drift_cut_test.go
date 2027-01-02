package agenttools

import "testing"

func TestTheCutSessionIsNoLongerReportedMissing(t *testing.T) {
	drift := newDrift(presentAsS1())
	drift.record("s1", []string{".mcp.json"})
	drift.cut = func(session string) bool { return session == "s1" }
	if missing := drift.missing(); len(missing) != 0 {
		t.Fatalf("missing herrscher entries of a cut session = %q, want none", missing)
	}
}

func TestTheOtherSessionsAreStillReportedMissingBesideACut(t *testing.T) {
	drift := newDrift(presentAsS1())
	drift.record("s1", []string{".mcp.json"})
	drift.record("s2", []string{".mcp.json"})
	drift.cut = func(session string) bool { return session == "s1" }
	missing := drift.missing()
	if len(missing) != 1 || missing[0] != "s2: .mcp.json" {
		t.Fatalf("missing herrscher entries = %q, want only s2", missing)
	}
}

func TestTheEntryOfACutSessionComesBackWhenTheCutIsLifted(t *testing.T) {
	drift := newDrift(presentAsS1())
	drift.record("s1", []string{".mcp.json"})
	cut := true
	drift.cut = func(string) bool { return cut }
	cut = false
	if missing := drift.missing(); len(missing) != 1 || missing[0] != "s1: .mcp.json" {
		t.Fatalf("missing herrscher entries after the lift = %q, want s1", missing)
	}
}
