package agent

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckSoulPromptRefusesABlankText(t *testing.T) {
	for _, text := range []string{"", "   ", "\n\t"} {
		if err := CheckSoulPrompt(text); !errors.Is(err, ErrSoulPromptEmpty) {
			t.Fatalf("CheckSoulPrompt(%q) = %v, want ErrSoulPromptEmpty", text, err)
		}
	}
}

func TestCheckSoulPromptCountsRunesNotBytes(t *testing.T) {
	atLimit := strings.Repeat("é", MaxSoulPromptRunes)
	if err := CheckSoulPrompt(atLimit); err != nil {
		t.Fatalf("a text of %d runes is refused: %v", MaxSoulPromptRunes, err)
	}
	overLimit := atLimit + "é"
	if _, found := errors.AsType[*SoulPromptTooLongError](CheckSoulPrompt(overLimit)); !found {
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
	for _, answer := range []string{"", "  ", "```\n```"} {
		if _, err := DraftedSoul(answer); !errors.Is(err, ErrSoulDraftEmpty) {
			t.Fatalf("DraftedSoul(%q) = %v, want ErrSoulDraftEmpty", answer, err)
		}
	}
}

func TestDraftedSoulIsRefusedOnlyOverTheSoulLimit(t *testing.T) {
	atLimit := strings.Repeat("é", MaxSoulRunes)
	soul, err := DraftedSoul(atLimit)
	if err != nil || soul != atLimit {
		t.Fatalf("a soul of %d runes: %d runes back, err %v", MaxSoulRunes, len(soul), err)
	}
	_, err = DraftedSoul(atLimit + "é")
	if long, found := errors.AsType[*SoulTooLongError](err); !found || long.Limit != MaxSoulRunes || long.Runes != MaxSoulRunes+1 {
		t.Fatalf("err = %v, want SoulTooLongError with its figures", err)
	}
}
