package agent

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckSoulInputRefusesABlankText(t *testing.T) {
	for _, text := range []string{"", "   ", "\n\t"} {
		if err := CheckSoulInput(text); !errors.Is(err, ErrSoulPromptEmpty) {
			t.Fatalf("CheckSoulInput(%q) = %v, want ErrSoulPromptEmpty", text, err)
		}
	}
}

func TestCheckSoulInputCountsRunesNotBytes(t *testing.T) {
	atLimit := strings.Repeat("é", MaxSoulPromptRunes)
	if err := CheckSoulInput(atLimit); err != nil {
		t.Fatalf("a text of %d runes is refused: %v", MaxSoulPromptRunes, err)
	}
	overLimit := atLimit + "é"
	if _, found := errors.AsType[*SoulPromptTooLongError](CheckSoulInput(overLimit)); !found {
		t.Fatalf("a text of %d runes is accepted, want SoulPromptTooLongError", MaxSoulPromptRunes+1)
	}
}

func TestCheckSoulDayRefusesOnlyWhenTheCapIsReached(t *testing.T) {
	if err := CheckSoulDay(0, 100); err != nil {
		t.Fatalf("no cap refused the draft: %v", err)
	}
	if err := CheckSoulDay(5, 4.99); err != nil {
		t.Fatalf("a spend under the cap refused the draft: %v", err)
	}
	if _, found := errors.AsType[*SoulDayCapError](CheckSoulDay(5, 5)); !found {
		t.Fatal("a spend at the cap is accepted, want SoulDayCapError")
	}
}

func TestStripCodeFenceKeepsTheSoulInside(t *testing.T) {
	cases := map[string]string{
		"You are Rin.":                      "You are Rin.",
		"```\nYou are Rin.\n```":            "You are Rin.",
		"```text\nYou are Rin.\n```":        "You are Rin.",
		"  ```markdown\nYou are Rin.\n``` ": "You are Rin.",
	}
	for input, want := range cases {
		if got := stripCodeFence(input); got != want {
			t.Fatalf("stripCodeFence(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestDraftRefusesAnEmptyDraft(t *testing.T) {
	roster := NewRoster(RosterNeeds{Store: NewStore(t.TempDir())})
	for _, answer := range []string{"", "  ", "```\n```"} {
		if _, err := roster.Draft(answer); !errors.Is(err, ErrSoulDraftEmpty) {
			t.Fatalf("Draft(%q) = %v, want ErrSoulDraftEmpty", answer, err)
		}
	}
}

func TestDraftRefusesADraftOverTheSoulBudget(t *testing.T) {
	store := NewStore(t.TempDir())
	store.SetUserBudget(3)
	roster := NewRoster(RosterNeeds{Store: store})
	_, err := roster.Draft("abcd")
	if _, found := errors.AsType[*SoulDraftTooLongError](err); !found {
		t.Fatal("a draft over the budget is accepted, want SoulDraftTooLongError")
	}
	soul, err := roster.Draft("abc")
	if err != nil || soul != "abc" {
		t.Fatalf("Draft at the budget = %q, %v", soul, err)
	}
}
