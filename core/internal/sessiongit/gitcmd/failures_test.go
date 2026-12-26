package gitcmd

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
)

func speaking(language i18n.Language) commands {
	return commands{Needs{Messages: clitext.NewMessages(), Language: func() i18n.Language { return language }}}
}

func TestSessionFailuresSayEachCauseInItsOwnWords(t *testing.T) {
	cases := []struct {
		verb   string
		causes []phrase
		cause  error
		key    clitext.Key
	}{
		{"git", checkoutPhrases(), sessiongit.ErrDetached, clitext.SessionGitDetached},
		{"git", checkoutPhrases(), sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{"git", checkoutPhrases(), gitref.ErrLooksLikeFlag, clitext.SessionGitBadBase},
		{"git", checkoutPhrases(), sessiondiff.ErrGit, clitext.SessionGitNotRepo},
		{"git", checkoutPhrases(), sessiongit.ErrRead, clitext.SessionGitRead},
		{"changes", changesPhrases(), sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{"changes", changesPhrases(), sessiondiff.ErrDiffShape, clitext.SessionChangesShape},
		{"changes", changesPhrases(), sessiondiff.ErrGit, clitext.SessionChangesGit},
		{"changes", changesPhrases(), gitref.ErrLooksLikeFlag, clitext.SessionChangesBadBase},
		{"files", filesPhrases(), sessiondiff.ErrGit, clitext.SessionChangesGit},
		{"commits", commitsPhrases(), sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{"commits", commitsPhrases(), sessiondiff.ErrStaleBase, clitext.WorktreeBaseStale},
		{"commits", commitsPhrases(), sessiondiff.ErrDiffShape, clitext.SessionCommitsShape},
		{"commits", commitsPhrases(), sessiondiff.ErrGit, clitext.SessionCommitsGit},
		{"commits", commitsPhrases(), gitref.ErrLooksLikeFlag, clitext.SessionCommitsBadBase},
	}
	messages := clitext.NewMessages()
	params := clitext.Params{clitext.ParamName: "alpha"}
	for _, c := range cases {
		t.Run(c.verb+"/"+string(c.key), func(t *testing.T) {
			want, err := messages.Text(i18n.English, c.key, params)
			if err != nil {
				t.Fatal(err)
			}
			got := speaking(i18n.English).explain(t.Context(), fmt.Errorf("wrapped: %w", c.cause), params, c.causes)
			if got == nil || got.Error() != want {
				t.Fatalf("failure = %v, want %q", got, want)
			}
		})
	}
}

func TestSessionFailuresSayEachGitRefusalInItsOwnWords(t *testing.T) {
	refusals := []struct {
		cause  error
		key    clitext.Key
		detail error
	}{
		{gitenv.WorktreeRedirectError{}, clitext.GitWorktreeRefused, nil},
		{gitenv.SettingsError{Err: errors.New("unreadable")}, clitext.GitSettingsUnreadable, errors.New("unreadable")},
	}
	verbs := map[string][]phrase{
		"git":     checkoutPhrases(),
		"changes": changesPhrases(),
		"files":   filesPhrases(),
		"commits": commitsPhrases(),
		"revert":  revertPhrases(),
	}
	messages := clitext.NewMessages()
	for verb, causes := range verbs {
		for _, refusal := range refusals {
			t.Run(verb+"/"+string(refusal.key), func(t *testing.T) {
				text, err := messages.Text(i18n.French, refusal.key, nil)
				if err != nil {
					t.Fatal(err)
				}
				want := text + messages.CauseDetail(i18n.French, refusal.detail)
				cause := fmt.Errorf("wrapped: %w", fmt.Errorf("%w: %w", sessiondiff.ErrGit, refusal.cause))
				got := speaking(i18n.French).explain(t.Context(), cause, clitext.Params{clitext.ParamName: "alpha"}, causes)
				if got == nil || got.Error() != want {
					t.Fatalf("failure = %v, want %q", got, want)
				}
			})
		}
	}
}
