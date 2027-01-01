package forgecmd

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestPRWordsTranslateEveryValueAndNameAnUnknownOne(t *testing.T) {
	c := commands{Needs{Messages: clitext.NewMessages()}}
	for _, language := range []i18n.Language{i18n.English, i18n.French} {
		assertEveryStateWord(t, c, language)
		assertEveryMergeWord(t, c, language)
		assertEveryConclusionWord(t, c, language)
	}
	word, err := c.stateWord(i18n.French, contracts.PullRequestState(99))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(word, "valeur inconnue") || !strings.Contains(word, "99") {
		t.Fatalf("unknown state renders %q, want the translated unknown-value text naming 99", word)
	}
}

func assertEveryStateWord(t *testing.T, c commands, language i18n.Language) {
	t.Helper()
	for _, value := range []contracts.PullRequestState{contracts.PullRequestOpen, contracts.PullRequestClosed, contracts.PullRequestMerged} {
		if word, err := c.stateWord(language, value); err != nil || word == "" {
			t.Fatalf("stateWord(%v, %v) = %q, %v", language, value, word, err)
		}
	}
}

func assertEveryMergeWord(t *testing.T, c commands, language i18n.Language) {
	t.Helper()
	for _, value := range []forge.MergeState{forge.MergeStateUnknown, forge.MergeStateClean, forge.MergeStateConflicting, forge.MergeStateBlocked, forge.MergeStateBehind, forge.MergeStateDraft} {
		if word, err := c.mergeWord(language, value); err != nil || word == "" {
			t.Fatalf("mergeWord(%v, %v) = %q, %v", language, value, word, err)
		}
	}
}

func assertEveryConclusionWord(t *testing.T, c commands, language i18n.Language) {
	t.Helper()
	for _, value := range []forge.CheckConclusion{forge.ConclusionNone, forge.ConclusionSuccess, forge.ConclusionFailure, forge.ConclusionNeutral, forge.ConclusionCancelled, forge.ConclusionSkipped, forge.ConclusionTimedOut, forge.ConclusionActionRequired, forge.ConclusionOther} {
		if word, err := c.conclusionWord(language, value); err != nil || word == "" {
			t.Fatalf("conclusionWord(%v, %v) = %q, %v", language, value, word, err)
		}
	}
}
