package worktreecmd_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

type phrase struct {
	key    clitext.Key
	params clitext.Params
}

func phrases() map[worktree.Refusal]phrase {
	about := clitext.Params{clitext.ParamName: "feat"}
	return map[worktree.Refusal]phrase{
		worktree.RefusedProject:         {key: clitext.WorktreeBranchesProject, params: about},
		worktree.RefusedProjectFolder:   {key: clitext.WorktreeBranchesNotRepo, params: about},
		worktree.RefusedRepository:      {key: clitext.WorktreeBranchesRepoNotRepo, params: about},
		worktree.RefusedOutside:         {key: clitext.WorktreeBranchesOutside, params: about},
		worktree.RefusedBranchName:      {key: clitext.WorktreeBranchBadName, params: about},
		worktree.RefusedBranchExists:    {key: clitext.WorktreeBranchExists, params: clitext.Params{clitext.ParamBranch: "feat"}},
		worktree.RefusedUnknownBranch:   {key: clitext.WorktreeBranchUnknown, params: about},
		worktree.RefusedCheckedOut:      {key: clitext.WorktreeDeleteBranchCheckedOut, params: about},
		worktree.RefusedNotMerged:       {key: clitext.WorktreeDeleteBranchNotMerged, params: about},
		worktree.RefusedMoved:           {key: clitext.WorktreeDeleteBranchMoved, params: about},
		worktree.RefusedNoBase:          {key: clitext.WorktreeDeleteBranchNoBase, params: about},
		worktree.RefusedStaleBase:       {key: clitext.WorktreeBaseStale, params: about},
		worktree.RefusedPartialReview:   {key: clitext.WorktreePruneTruncated, params: nil},
		worktree.RefusedUnconfirmedPlan: {key: clitext.WorktreePruneUnconfirmed, params: clitext.Params{clitext.ParamValue: "feat"}},
		worktree.RefusedWorktreePath:    {key: clitext.WorktreeDeletePathRefused, params: clitext.Params{clitext.ParamPath: "feat"}},
		worktree.RefusedOccupied:        {key: clitext.WorktreeDeleteOccupied, params: about},
		worktree.RefusedBrokenWorktree:  {key: clitext.WorktreeDeleteBroken, params: clitext.Params{clitext.ParamPath: "feat"}},
		worktree.RefusedOrphanCommit:    {key: clitext.WorktreeDeleteOrphan, params: clitext.Params{clitext.ParamValue: "feat"}},
		worktree.RefusedUncommitted:     {key: clitext.WorktreeUncommitted, params: about},
		worktree.RefusedForbidden:       {key: clitext.WorktreeBranchForbidden, params: about},
		worktree.RefusedReserved:        {key: clitext.WorktreeDeleteReserved, params: clitext.Params{clitext.ParamPath: "feat"}},
	}
}

func TestExplainSaysEveryRefusalInTheLanguageOfTheCaller(t *testing.T) {
	messages := clitext.NewMessages()
	for refusal, said := range phrases() {
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			want, err := messages.Text(lang, said.key, said.params)
			if err != nil {
				t.Fatal(err)
			}
			refused := &worktree.RefusedError{Refusal: refusal, Subject: "feat"}
			explained := worktreecmd.Explain(messages, lang, refused)
			if !strings.Contains(explained.Error(), want) {
				t.Errorf("%s in %s = %q, want %q", refusal, lang, explained, want)
			}
			if !errors.Is(explained, refused) {
				t.Errorf("%s in %s lost the refusal it explains", refusal, lang)
			}
		}
	}
}

func TestExplainEscapesTheSubject(t *testing.T) {
	explained := worktreecmd.Explain(clitext.NewMessages(), i18n.English, &worktree.RefusedError{Refusal: worktree.RefusedProject, Subject: "a\x1b[31mb"})
	if strings.Contains(explained.Error(), "\x1b") {
		t.Fatalf("explained = %q, want no terminal sequence", explained)
	}
}

func TestExplainLeavesAnyOtherErrorAlone(t *testing.T) {
	failure := errors.New("git is gone")
	if got := worktreecmd.Explain(clitext.NewMessages(), i18n.English, failure); !errors.Is(got, failure) || got.Error() != failure.Error() {
		t.Fatalf("Explain = %v, want %v itself", got, failure)
	}
}
