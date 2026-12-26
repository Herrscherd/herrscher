package host

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

func TestSessionFailuresSayEachCauseInItsOwnWords(t *testing.T) {
	cases := []struct {
		verb   string
		causes []failureCause
		cause  error
		key    clitext.Key
	}{
		{"git", sessionGitFailures(), errSessionGitDetached, clitext.SessionGitDetached},
		{"git", sessionGitFailures(), sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{"git", sessionGitFailures(), gitref.ErrLooksLikeFlag, clitext.SessionGitBadBase},
		{"git", sessionGitFailures(), sessiondiff.ErrGit, clitext.SessionGitNotRepo},
		{"git", sessionGitFailures(), errSessionGitRead, clitext.SessionGitRead},
		{"changes", sessionChangesFailures(), sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{"changes", sessionChangesFailures(), sessiondiff.ErrDiffShape, clitext.SessionChangesShape},
		{"changes", sessionChangesFailures(), sessiondiff.ErrGit, clitext.SessionChangesGit},
		{"changes", sessionChangesFailures(), gitref.ErrLooksLikeFlag, clitext.SessionChangesBadBase},
		{"files", sessionFilesFailures(), sessiondiff.ErrGit, clitext.SessionChangesGit},
		{"commits", sessionCommitsFailures(), sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{"commits", sessionCommitsFailures(), sessiondiff.ErrStaleBase, clitext.WorktreeBaseStale},
		{"commits", sessionCommitsFailures(), sessiondiff.ErrDiffShape, clitext.SessionCommitsShape},
		{"commits", sessionCommitsFailures(), sessiondiff.ErrGit, clitext.SessionCommitsGit},
		{"commits", sessionCommitsFailures(), gitref.ErrLooksLikeFlag, clitext.SessionCommitsBadBase},
	}
	messages := clitext.NewMessages()
	params := clitext.Params{clitext.ParamName: "alpha"}
	for _, c := range cases {
		t.Run(c.verb+"/"+string(c.key), func(t *testing.T) {
			want, err := messages.Text(i18n.English, c.key, params)
			if err != nil {
				t.Fatal(err)
			}
			got := localizeFailure(messages, i18n.English, params, fmt.Errorf("wrapped: %w", c.cause), c.causes)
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
	verbs := map[string][]failureCause{
		"git":     sessionGitFailures(),
		"changes": sessionChangesFailures(),
		"files":   sessionFilesFailures(),
		"commits": sessionCommitsFailures(),
		"revert":  sessionRevertFailures(),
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
				got := localizeFailure(messages, i18n.French, clitext.Params{clitext.ParamName: "alpha"}, cause, causes)
				if got == nil || got.Error() != want {
					t.Fatalf("failure = %v, want %q", got, want)
				}
			})
		}
	}
}
