package agentcmd_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type drafted struct {
	Soul string `json:"soul"`
}

func TestSoulWriteDraftsASoulFromThePrompt(t *testing.T) {
	opened := newDesk(t)
	opened.drafter.answer = "You are Rin, a calm reviewer."
	got := decoded[drafted](t, opened.must(t, "agent", "soul", "write", "--prompt", "a calm reviewer", "--json"))
	if got.Soul != "You are Rin, a calm reviewer." {
		t.Fatalf("soul = %q", got.Soul)
	}
	if len(opened.drafter.prompts) != 1 || !strings.Contains(opened.drafter.prompts[0], "<request>\na calm reviewer\n</request>") {
		t.Fatalf("prompts = %q, want the phrase between request tags", opened.drafter.prompts)
	}
	if strings.Contains(opened.drafter.prompts[0], "<soul>") {
		t.Fatalf("a draft without --soul carries a soul: %q", opened.drafter.prompts[0])
	}
}

func TestSoulWriteRewritesTheSoulGiven(t *testing.T) {
	opened := newDesk(t)
	opened.drafter.answer = "You are Rin, briefer."
	opened.must(t, "agent", "soul", "write", "--prompt", "be briefer", "--soul", "You are Rin, long-winded.", "--json")
	prompt := opened.drafter.prompts[0]
	if !strings.Contains(prompt, "<soul>\nYou are Rin, long-winded.\n</soul>") || !strings.Contains(prompt, "be briefer") {
		t.Fatalf("prompt = %q, want the soul and the phrase between tags", prompt)
	}
}

func TestSoulWriteStripsCodeFences(t *testing.T) {
	opened := newDesk(t)
	opened.drafter.answer = "```text\nYou are Rin.\n```"
	if got := decoded[drafted](t, opened.must(t, "agent", "soul", "write", "--prompt", "rin", "--json")); got.Soul != "You are Rin." {
		t.Fatalf("soul = %q, want the fence stripped", got.Soul)
	}
}

func TestSoulWriteSavesNothing(t *testing.T) {
	opened := newDesk(t)
	opened.drafter.answer = "You are Rin."
	opened.must(t, "agent", "soul", "write", "--prompt", "rin")
	if got := decoded[[]shownShared](t, opened.must(t, "soul", "shared", "--json")); len(got) != 0 {
		t.Fatalf("shared souls = %+v, want none after a draft", got)
	}
}

func TestSoulWriteRefusesAnEmptyPromptBeforeTheTurn(t *testing.T) {
	opened := newDesk(t)
	err := opened.refused(t, "agent", "soul", "write", "--prompt", "   ")
	if !errors.Is(err, agent.ErrSoulPromptEmpty) {
		t.Fatalf("err = %v, want ErrSoulPromptEmpty", err)
	}
	if len(opened.drafter.prompts) != 0 {
		t.Fatalf("a turn ran for an empty prompt: %q", opened.drafter.prompts)
	}
}

func TestSoulWriteRefusesAPromptOverTheLimitBeforeTheTurn(t *testing.T) {
	opened := newDesk(t)
	err := opened.refused(t, "agent", "soul", "write", "--prompt", strings.Repeat("a", agent.MaxSoulPromptRunes+1))
	if _, found := errors.AsType[*agent.SoulPromptTooLongError](err); !found {
		t.Fatalf("err = %v, want SoulPromptTooLongError", err)
	}
	if len(opened.drafter.prompts) != 0 {
		t.Fatalf("a turn ran for a long prompt: %q", opened.drafter.prompts)
	}
}

func TestSoulWriteRefusesAnEmptyDraft(t *testing.T) {
	opened := newDesk(t)
	opened.drafter.answer = "```\n  \n```"
	if err := opened.refused(t, "agent", "soul", "write", "--prompt", "rin"); !errors.Is(err, agent.ErrSoulDraftEmpty) {
		t.Fatalf("err = %v, want ErrSoulDraftEmpty", err)
	}
}

func TestSoulWriteRefusesADraftOverTheSoulLimit(t *testing.T) {
	opened := newDesk(t)
	opened.drafter.answer = strings.Repeat("a", agent.MaxSoulRunes+1)
	requireKey(t, opened.refused(t, "agent", "soul", "write", "--prompt", "rin"), clitext.HostErrSoulTooLong)
}

func TestSoulWriteRewritesASoulLongerThanAPhrase(t *testing.T) {
	opened := newDesk(t)
	opened.drafter.answer = "You are Rin."
	opened.must(t, "agent", "soul", "write", "--prompt", "shorter", "--soul", strings.Repeat("a", agent.MaxSoulRunes))
}

func TestSoulWriteRefusesASoulOverTheSoulLimitBeforeTheTurn(t *testing.T) {
	opened := newDesk(t)
	requireKey(t, opened.refused(t, "agent", "soul", "write", "--prompt", "shorter", "--soul", strings.Repeat("a", agent.MaxSoulRunes+1)), clitext.HostErrSoulTooLong)
	if len(opened.drafter.prompts) != 0 {
		t.Fatal("a turn ran for a soul over the limit")
	}
}

func TestSoulWriteSurfacesTheDayCapRefusal(t *testing.T) {
	opened := newDesk(t)
	opened.drafter.err = &agent.SoulDayCapError{Cap: 5, Spent: 6}
	if _, found := errors.AsType[*agent.SoulDayCapError](opened.refused(t, "agent", "soul", "write", "--prompt", "rin")); !found {
		t.Fatal("want SoulDayCapError from the drafter to reach the operator")
	}
}
