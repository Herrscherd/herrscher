package skillopening

import (
	"testing"
	"time"
)

func skillsProvided() map[string]int {
	return map[string]int{"deploy": 3, "review": 1}
}

func namesOf(openings []Opening) []string {
	names := make([]string, 0, len(openings))
	for _, opening := range openings {
		names = append(names, opening.Skill)
	}
	return names
}

func TestTurnCountsAMarkedSkillWithItsProvidedVersion(t *testing.T) {
	turn := NewTurn(skillsProvided())
	turn.Marked([]string{"deploy"})
	got := turn.Openings(openingNow(), "claude", "t1")
	if len(got) != 1 || got[0].Skill != "deploy" || got[0].Version != 3 || got[0].Turn != "t1" || got[0].Agent != "claude" || !got[0].Time.Equal(openingNow()) {
		t.Fatalf("Openings = %+v, want deploy v3 of turn t1 for claude", got)
	}
}

func TestTurnCountsASkillOpenedByASucceededCallOnly(t *testing.T) {
	turn := NewTurn(skillsProvided())
	turn.Started("c1", "deploy")
	turn.Started("c2", "review")
	turn.Succeeded("c1")
	got := turn.Openings(openingNow(), "claude", "t1")
	if names := namesOf(got); len(names) != 1 || names[0] != "deploy" {
		t.Fatalf("Openings = %v, want only deploy, the call that succeeded", names)
	}
}

func TestTurnCountsNothingForAFailedOrUnfinishedCall(t *testing.T) {
	turn := NewTurn(skillsProvided())
	turn.Started("c1", "deploy")
	turn.Succeeded("unknown")
	if got := turn.Openings(openingNow(), "claude", "t1"); len(got) != 0 {
		t.Fatalf("Openings = %v, want none while the call never succeeded", namesOf(got))
	}
}

func TestTurnCountsASkillOnceWhateverTheSourcesSay(t *testing.T) {
	turn := NewTurn(skillsProvided())
	turn.Marked([]string{"deploy"})
	turn.Started("c1", "deploy")
	turn.Succeeded("c1")
	turn.Marked([]string{"deploy", "deploy"})
	if got := turn.Openings(openingNow(), "claude", "t1"); len(got) != 1 {
		t.Fatalf("Openings = %v, want deploy once", namesOf(got))
	}
}

func TestTurnIgnoresSkillsTheSessionWasNotProvided(t *testing.T) {
	turn := NewTurn(skillsProvided())
	turn.Marked([]string{"unknown", "secret"})
	turn.Started("c1", "unknown")
	turn.Succeeded("c1")
	if got := turn.Openings(openingNow(), "claude", "t1"); len(got) != 0 {
		t.Fatalf("Openings = %v, want none for skills not provided", namesOf(got))
	}
}

func TestTurnIgnoresAStartedCallWithoutASkillName(t *testing.T) {
	turn := NewTurn(skillsProvided())
	turn.Started("c1", "")
	turn.Succeeded("c1")
	if got := turn.Openings(openingNow(), "", ""); len(got) != 0 {
		t.Fatalf("Openings = %v, want none", namesOf(got))
	}
}

func TestTurnOpeningsLeaveTheAgentEmptyForNoAgent(t *testing.T) {
	turn := NewTurn(skillsProvided())
	turn.Marked([]string{"review"})
	got := turn.Openings(time.Time{}, "", "t9")
	if len(got) != 1 || got[0].Agent != "" || got[0].Turn != "t9" {
		t.Fatalf("Openings = %+v, want review with no agent in turn t9", got)
	}
}
