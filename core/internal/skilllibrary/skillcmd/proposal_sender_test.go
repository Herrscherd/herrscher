package skillcmd

import (
	"strings"
	"testing"
)

func TestAProposalFromASessionNamesTheSessionAndTheAgentItRuns(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.sessions.agents = map[string]string{"lead": "scout"}
	if _, err := b.run(t, leadSession, "propose", "notes", "--body="+markdown("notes", "two")); err != nil {
		t.Fatalf("session propose: %v", err)
	}
	encoded := b.mustRunJSON(t, alice, "proposal", "notes", "1")
	if !strings.Contains(encoded, `"session":"lead"`) || !strings.Contains(encoded, `"agent":"scout"`) {
		t.Fatalf("proposal json = %s, want the session and its agent", encoded)
	}
}

func TestAProposalFromASessionWithoutAnAgentOmitsTheAgent(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	if _, err := b.run(t, leadSession, "propose", "notes", "--body="+markdown("notes", "two")); err != nil {
		t.Fatalf("session propose: %v", err)
	}
	encoded := b.mustRunJSON(t, alice, "proposal", "notes", "1")
	if !strings.Contains(encoded, `"session":"lead"`) {
		t.Fatalf("proposal json = %s, want the session", encoded)
	}
	if strings.Contains(encoded, `"agent":`) {
		t.Fatalf("proposal json = %s, want no agent key", encoded)
	}
}

func TestAPersonProposalNamesNeitherSessionNorAgent(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.sessions.agents = map[string]string{"lead": "scout"}
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "two"))
	encoded := b.mustRunJSON(t, alice, "proposal", "notes", "1")
	if strings.Contains(encoded, `"session"`) || strings.Contains(encoded, `"agent":`) {
		t.Fatalf("person proposal json = %s, want neither session nor agent", encoded)
	}
}
