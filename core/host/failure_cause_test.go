package host

import (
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
		{"git", sessionGitFailures(), gitenv.WorktreeRedirectError{}, clitext.GitWorktreeRefused},
		{"changes", sessionChangesFailures(), gitenv.WorktreeRedirectError{}, clitext.GitWorktreeRefused},
		{"revert", sessionRevertFailures(), gitenv.WorktreeRedirectError{}, clitext.GitWorktreeRefused},
		{"git", sessionGitFailures(), errSessionGitDetached, clitext.SessionGitDetached},
		{"git", sessionGitFailures(), sessiondiff.ErrNoBase, clitext.SessionGitNoBase},
		{"git", sessionGitFailures(), gitref.ErrLooksLikeFlag, clitext.SessionGitBadBase},
		{"git", sessionGitFailures(), sessiondiff.ErrGit, clitext.SessionGitNotRepo},
		{"git", sessionGitFailures(), errSessionGitRead, clitext.SessionGitRead},
		{"changes", sessionChangesFailures(), sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{"changes", sessionChangesFailures(), sessiondiff.ErrDiffShape, clitext.SessionChangesShape},
		{"changes", sessionChangesFailures(), sessiondiff.ErrGit, clitext.SessionChangesGit},
		{"changes", sessionChangesFailures(), gitref.ErrLooksLikeFlag, clitext.SessionChangesBadBase},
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
