package bridge

import (
	"testing"
	"time"
)

func openingInstant() time.Time {
	return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
}

func skillsProvided() map[string]int {
	return map[string]int{"deploy": 3, "review": 1}
}

func namesOf(openings []SkillOpening) []string {
	names := make([]string, 0, len(openings))
	for _, opening := range openings {
		names = append(names, opening.Skill)
	}
	return names
}

func TestTurnCountsAMarkedSkillWithItsProvidedVersion(t *testing.T) {
	turn := newOpenedSkills(skillsProvided(), nil)
	turn.marked([]string{"deploy"})
	got := turn.openings(openingInstant(), "builder", "t1")
	if len(got) != 1 || got[0].Skill != "deploy" || got[0].Version != 3 || got[0].Turn != "t1" || got[0].Agent != "builder" || !got[0].Time.Equal(openingInstant()) {
		t.Fatalf("Openings = %+v, want deploy v3 of turn t1 for builder", got)
	}
}

func TestTurnCountsASkillOpenedByASucceededCallOnly(t *testing.T) {
	turn := newOpenedSkills(skillsProvided(), nil)
	turn.started("c1", "deploy")
	turn.started("c2", "review")
	turn.succeeded("c1")
	got := turn.openings(openingInstant(), "builder", "t1")
	if names := namesOf(got); len(names) != 1 || names[0] != "deploy" {
		t.Fatalf("Openings = %v, want only deploy, the call that succeeded", names)
	}
}

func TestTurnCountsNothingForAFailedOrUnfinishedCall(t *testing.T) {
	turn := newOpenedSkills(skillsProvided(), nil)
	turn.started("c1", "deploy")
	turn.succeeded("unknown")
	if got := turn.openings(openingInstant(), "builder", "t1"); len(got) != 0 {
		t.Fatalf("Openings = %v, want none while the call never succeeded", namesOf(got))
	}
}

func TestTurnCountsASkillOnceWhateverTheSourcesSay(t *testing.T) {
	turn := newOpenedSkills(skillsProvided(), nil)
	turn.marked([]string{"deploy"})
	turn.started("c1", "deploy")
	turn.succeeded("c1")
	turn.marked([]string{"deploy", "deploy"})
	if got := turn.openings(openingInstant(), "builder", "t1"); len(got) != 1 {
		t.Fatalf("Openings = %v, want deploy once", namesOf(got))
	}
}

func TestTurnIgnoresSkillsTheSessionWasNotProvided(t *testing.T) {
	turn := newOpenedSkills(skillsProvided(), nil)
	turn.marked([]string{"unknown", "secret"})
	turn.started("c1", "unknown")
	turn.succeeded("c1")
	if got := turn.openings(openingInstant(), "builder", "t1"); len(got) != 0 {
		t.Fatalf("Openings = %v, want none for skills not provided", namesOf(got))
	}
}

func TestTurnIgnoresAStartedCallWithoutASkillName(t *testing.T) {
	turn := newOpenedSkills(skillsProvided(), nil)
	turn.started("c1", "")
	turn.succeeded("c1")
	if got := turn.openings(openingInstant(), "", ""); len(got) != 0 {
		t.Fatalf("Openings = %v, want none", namesOf(got))
	}
}

func TestTurnOpeningsLeaveTheAgentEmptyForNoAgent(t *testing.T) {
	turn := newOpenedSkills(skillsProvided(), nil)
	turn.marked([]string{"review"})
	got := turn.openings(time.Time{}, "", "t9")
	if len(got) != 1 || got[0].Agent != "" || got[0].Turn != "t9" {
		t.Fatalf("Openings = %+v, want review with no agent in turn t9", got)
	}
}

func learnedOf() map[string]string {
	return map[string]string{"notes": "agents/alpha/skills/notes", "deploy": "agents/alpha/skills/deploy"}
}

func TestTurnCountsALearnedSkillByItsKeyWhenMarked(t *testing.T) {
	turn := newOpenedSkills(nil, learnedOf())
	turn.marked([]string{"notes"})
	got := turn.openings(openingInstant(), "alpha", "t1")
	if len(got) != 1 || got[0].Skill != "agents/alpha/skills/notes" || got[0].Version != 0 {
		t.Fatalf("Openings = %+v, want the learned key of notes at version 0", got)
	}
}

func TestTurnCountsALearnedSkillByItsKeyWhenACallSucceeds(t *testing.T) {
	turn := newOpenedSkills(nil, learnedOf())
	turn.started("c1", "notes")
	turn.succeeded("c1")
	if names := namesOf(turn.openings(openingInstant(), "alpha", "t1")); len(names) != 1 || names[0] != "agents/alpha/skills/notes" {
		t.Fatalf("Openings = %v, want the learned key of notes", names)
	}
}

func TestTurnCountsTheLibrarySkillWhenALearnedOneHasItsName(t *testing.T) {
	turn := newOpenedSkills(skillsProvided(), learnedOf())
	turn.marked([]string{"deploy"})
	got := turn.openings(openingInstant(), "alpha", "t1")
	if len(got) != 1 || got[0].Skill != "deploy" || got[0].Version != 3 {
		t.Fatalf("Openings = %+v, want the library deploy v3 only", got)
	}
}

func TestTurnCountsALearnedSkillOnceWhateverTheSources(t *testing.T) {
	turn := newOpenedSkills(nil, learnedOf())
	turn.marked([]string{"notes", "notes"})
	turn.started("c1", "notes")
	turn.succeeded("c1")
	if names := namesOf(turn.openings(openingInstant(), "alpha", "t1")); len(names) != 1 {
		t.Fatalf("Openings = %v, want notes once", names)
	}
}
