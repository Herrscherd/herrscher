package forgecmd

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/localized"
)

func withFacts(facts sessionforge.Facts, err error) error {
	return &sessionforge.RefusalError{Facts: facts, Cause: err}
}

func TestSessionPRFaultsMapToTheirKey(t *testing.T) {
	c := commands{Needs{Messages: clitext.NewMessages()}}
	numbered := sessionforge.Facts{Number: 7, Head: "abc123"}
	cases := []struct {
		name  string
		err   error
		facts sessionforge.Facts
		want  clitext.Key
	}{
		{"forbidden", contractsforge.ErrForbidden, sessionforge.Facts{}, clitext.SessionPRForbidden},
		{"forbidden wrapped", fmt.Errorf("reply: %w", contractsforge.ErrForbidden), sessionforge.Facts{}, clitext.SessionPRForbidden},
		{"not found", contractsforge.ErrNotFound, sessionforge.Facts{}, clitext.SessionPRForgeNotFound},
		{"repository refused", sessionforge.ErrRepositoryRefused, sessionforge.Facts{}, clitext.SessionPRRepositoryRefused},
		{"record mismatch", forge.ErrPullRequestMismatch, sessionforge.Facts{}, clitext.SessionPRRecordMismatch},
		{"empty comment", fmt.Errorf("reply: %w", contractsforge.ErrEmptyComment), sessionforge.Facts{}, clitext.SessionPRCommentEmpty},
		{"invalid ref", contractsforge.ErrInvalidRef, sessionforge.Facts{}, clitext.SessionPRRefInvalid},
		{"diff path", contractsforge.ErrInvalidDiffPath, sessionforge.Facts{Value: "a.go"}, clitext.SessionPRDiffPathInvalid},
		{"diff line", contractsforge.ErrInvalidDiffLine, sessionforge.Facts{Value: "x"}, clitext.SessionPRDiffLineInvalid},
		{"diff side", contractsforge.ErrInvalidDiffSide, sessionforge.Facts{Value: "up"}, clitext.SessionPRDiffSideInvalid},
		{"head moved", contractsforge.ErrHeadMoved, numbered, clitext.SessionPRHeadMoved},
		{"review body", contractsforge.ErrReviewBodyRequired, numbered, clitext.SessionPRReviewBodyRequired},
		{"write refused", fmt.Errorf("review: %w", contractsforge.ErrWriteRefused), numbered, clitext.SessionPRWriteRefused},
		{"merge refused", &contractsforge.MergeRefusedError{State: contractsforge.MergeStateConflicting}, numbered, clitext.SessionPRMergeRefused},
		{"origin without remote", &sessionforge.OriginError{Dir: "/repo", Cause: sessionforge.ErrNoOrigin}, sessionforge.Facts{}, clitext.SessionPRNoOrigin},
		{"origin invalid", &sessionforge.OriginError{Dir: "/repo", Cause: fmt.Errorf("parse: %w", contractsforge.ErrInvalidRepoRef)}, sessionforge.Facts{}, clitext.SessionPROriginInvalid},
		{"origin read", &sessionforge.OriginError{Dir: "/repo", Cause: errors.New("unreadable")}, sessionforge.Facts{}, clitext.SessionPROriginRead},
		{"no base", sessionforge.ErrNoBase, sessionforge.Facts{}, clitext.SessionPRNoBase},
		{"wrong host", contractsforge.ErrWrongHost, sessionforge.Facts{}, clitext.SessionPRWrongHost},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := c.explain(i18n.French, withFacts(tc.facts, tc.err))
			loc, ok := errors.AsType[*localized.Error](got)
			if !ok {
				t.Fatalf("explain(%v) = %T, want a localized error", tc.err, got)
			}
			if loc.Key() != tc.want {
				t.Fatalf("explain(%v) key = %q, want %q", tc.err, loc.Key(), tc.want)
			}
		})
	}
}

func TestSessionPRFaultsNeedTheNumberForTheirFieldsAndFallBackWithout(t *testing.T) {
	c := commands{Needs{Messages: clitext.NewMessages()}}
	got := c.explain(i18n.French, contractsforge.ErrHeadMoved)
	loc, ok := errors.AsType[*localized.Error](got)
	if !ok || loc.Key() != clitext.SessionPRFailed {
		t.Fatalf("a head move without a pull request number = %v, want the generic fallback", got)
	}
}

func TestSessionPRFaultsFallBackLocalizedForAnUnknownError(t *testing.T) {
	c := commands{Needs{Messages: clitext.NewMessages()}}
	cause := errors.New("not a relative path inside the repository")
	got := c.explain(i18n.French, cause)
	loc, ok := errors.AsType[*localized.Error](got)
	if !ok {
		t.Fatalf("explain(unknown) = %T, want a localized error", got)
	}
	if loc.Key() != clitext.SessionPRFailed {
		t.Fatalf("unknown error key = %q, want %q", loc.Key(), clitext.SessionPRFailed)
	}
	french, err := loc.Render(i18n.French)
	if err != nil {
		t.Fatalf("Render(fr) error = %v", err)
	}
	if !strings.HasPrefix(french, "la commande pull request a échoué : ") {
		t.Fatalf("Render(fr) = %q, want the French phrase first with the English detail after it", french)
	}
	if !strings.HasSuffix(french, cause.Error()) {
		t.Fatalf("Render(fr) = %q, want the raw English cause as detail", french)
	}
}

func TestSessionPRFaultsRenderEveryGitRefusalInFrench(t *testing.T) {
	c := commands{Needs{Messages: clitext.NewMessages()}}
	refusals := []error{
		gitenv.UploadPackRefusalError{Key: "remote.origin.uploadpack"},
		gitenv.ConfigRefusalError{Key: "core.hooksPath"},
		gitenv.RecursionRefusalError{Option: "--recurse-submodules"},
		gitenv.CommandConfigRefusalError{Verb: "fetch", Key: "remote.origin.uploadpack"},
		gitenv.ProgramOptionRefusalError{Option: "--upload-pack"},
		gitenv.OriginRefusalError{Origin: "-oProxyCommand=x"},
		gitenv.UnknownGlobalOptionError{Option: "--future-opt"},
		gitenv.GlobalRedirectRefusalError{Option: "--git-dir"},
		gitenv.UnknownVerbError{Verb: "future-verb"},
		gitenv.EnvironmentConfigRefusalError{Key: "GIT_SSH_COMMAND"},
		gitenv.SettingsError{Err: errors.New("boom")},
	}
	for _, refusal := range refusals {
		t.Run(fmt.Sprintf("%T", refusal), func(t *testing.T) {
			assertGitRefusalRendersInFrench(t, c, refusal)
		})
	}
}

func assertGitRefusalRendersInFrench(t *testing.T, c commands, refusal error) {
	t.Helper()
	wrapped := fmt.Errorf("pull request: %w", refusal)
	got := c.explain(i18n.French, wrapped)
	loc, ok := errors.AsType[*localized.Error](got)
	if !ok || loc.Key() != clitext.SessionPRFailed {
		t.Fatalf("explain(%T) = %v, want the localized failure key", refusal, got)
	}
	local, found := c.Messages.ErrorText(i18n.French, refusal)
	if !found {
		t.Fatalf("ErrorText(fr, %T) not found", refusal)
	}
	french, err := loc.Render(i18n.French)
	if err != nil {
		t.Fatalf("Render(fr) error = %v", err)
	}
	if !strings.Contains(french, local) || strings.Contains(french, refusal.Error()) {
		t.Fatalf("Render(fr) = %q, want the French refusal %q and no English %q", french, local, refusal.Error())
	}
}

func TestSessionPRFaultsTakeTheFirstTableEntryOfAWrappedChain(t *testing.T) {
	c := commands{Needs{Messages: clitext.NewMessages()}}
	cases := []struct {
		name string
		err  error
	}{
		{"joined forge and repository refusal", errors.Join(contractsforge.ErrNotFound, contractsforge.ErrInvalidRef)},
		{"joined repository then forge", errors.Join(contractsforge.ErrInvalidRef, contractsforge.ErrNotFound)},
		{"wrapped twice", fmt.Errorf("%w: %w", contractsforge.ErrInvalidRef, contractsforge.ErrNotFound)},
		{"forge with a git refusal", errors.Join(gitenv.UnknownVerbError{Verb: "future-verb"}, contractsforge.ErrNotFound)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := c.explain(i18n.French, tc.err)
			loc, ok := errors.AsType[*localized.Error](got)
			if !ok {
				t.Fatalf("faultError = %T, want a localized error", got)
			}
			if loc.Key() != clitext.SessionPRForgeNotFound {
				t.Fatalf("key = %q, want %q: the forge entry comes first in the table", loc.Key(), clitext.SessionPRForgeNotFound)
			}
		})
	}
}
