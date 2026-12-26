package agentcmd_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type shownVersion struct {
	Soul      string    `json:"soul"`
	CreatedAt time.Time `json:"createdAt"`
}

type shownShared struct {
	Name   string `json:"name"`
	Agents int    `json:"agents"`
	Soul   string `json:"soul"`
}

func TestAgentShowCountsTheSessionsAndDatesTheAgent(t *testing.T) {
	opened := deskWithRin(t)
	opened.sessions[rin] = []string{"work", "draft"}
	got := opened.shown(t, rin)
	if got.SessionCount != 2 {
		t.Fatalf("sessionCount = %d, want 2", got.SessionCount)
	}
	if _, err := time.Parse(time.RFC3339, got.CreatedAt); err != nil {
		t.Fatalf("createdAt = %q, want a date: %v", got.CreatedAt, err)
	}
}

func TestOnlyTheDefaultReviewerListsTheOthersPullRequests(t *testing.T) {
	opened := deskWithRin(t)
	opened.reviewed = []string{"zoe", rin, "amy"}
	if got := opened.shown(t, rin).Reviews; len(got) != 0 {
		t.Fatalf("reviews before being the reviewer = %v, want none", got)
	}
	opened.must(t, "agent", "set-default-reviewer", rin)
	if got := opened.shown(t, rin).Reviews; !slices.Equal(got, []string{"amy", "zoe"}) {
		t.Fatalf("reviews = %v, want the other agents in order", got)
	}
}

func TestAgentShowTellsTheMemoryCountOnlyWhenItIsKnown(t *testing.T) {
	opened := deskWithRin(t)
	if text := opened.must(t, "agent", "show", rin, "--json"); strings.Contains(text, "memoryCount") {
		t.Fatalf("%s, want no memoryCount while it is unknown", text)
	}
	opened.memories = map[string]int{rin: 0}
	if got := opened.shown(t, rin).MemoryCount; got == nil || *got != 0 {
		t.Fatalf("memoryCount = %v, want a known zero", got)
	}
}

func TestAgentNamesAreAcceptedByPosition(t *testing.T) {
	opened := newDesk(t)
	opened.must(t, "agent", "create", rin, "--soul", "first")
	opened.must(t, "agent", "set-description", rin, "Reviews diffs")
	opened.must(t, "agent", "set-soul", rin, "--soul", "second")
	if got := opened.shown(t, rin); got.Description != "Reviews diffs" || got.Soul != "second" {
		t.Fatalf("profile = %+v, want the values given by position", got)
	}
	versions := decoded[[]shownVersion](t, opened.must(t, "agent", "soul", "history", rin, "--json"))
	if len(versions) != 2 || versions[0].Soul != "second" || versions[1].Soul != "first" || versions[0].CreatedAt.IsZero() {
		t.Fatalf("history = %+v, want second then first, dated", versions)
	}
	opened.must(t, "agent", "rename", rin, "kai")
	opened.must(t, "agent", "delete", "kai")
	if opened.has(rin) || opened.has("kai") {
		t.Fatal("the renamed agent was not deleted")
	}
}

func TestAnAgentCommandRefusesAnExtraName(t *testing.T) {
	opened := deskWithRin(t)
	requireMention(t, opened.refused(t, "agent", "delete", rin, "other"), "other")
	if !opened.has(rin) {
		t.Fatal("the agent was deleted although the command was refused")
	}
}

func TestSoulHistoryRefusesAnUnknownAgent(t *testing.T) {
	requireCode(t, newDesk(t).refused(t, "agent", "soul", "history", "ghost"), contracts.CodeAgentNotFound)
}

func TestTheSharedSoulIsReadBackOnceSet(t *testing.T) {
	opened := deskWithRin(t)
	if got := decoded[[]shownShared](t, opened.must(t, "soul", "shared", "--json")); len(got) != 0 {
		t.Fatalf("shared souls = %+v, want none before one is set", got)
	}
	opened.must(t, "soul", "set-shared", "--name", "USER.md", "--soul", "Be brief.")
	got := decoded[[]shownShared](t, opened.must(t, "soul", "shared", "--json"))
	if want := []shownShared{{Name: "USER.md", Agents: 1, Soul: "Be brief."}}; !slices.Equal(got, want) {
		t.Fatalf("shared souls = %+v, want %+v", got, want)
	}
}
