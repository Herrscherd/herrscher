package host

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

func TestSessionPRFaultsMapToTheirKey(t *testing.T) {
	p := sessionPRs{messages: clitext.NewMessages()}
	numbered := prFacts{number: 7, head: "abc123"}
	cases := []struct {
		name  string
		err   error
		facts prFacts
		want  clitext.Key
	}{
		{"forbidden", contracts.ErrForgeForbidden, prFacts{}, clitext.SessionPRForbidden},
		{"forbidden wrapped", fmt.Errorf("reply: %w", contracts.ErrForgeForbidden), prFacts{}, clitext.SessionPRForbidden},
		{"not found", contracts.ErrForgeNotFound, prFacts{}, clitext.SessionPRForgeNotFound},
		{"repository refused", connectors.ErrRepositoryRefused, prFacts{}, clitext.SessionPRRepositoryRefused},
		{"record mismatch", state.ErrPullRequestMismatch, prFacts{}, clitext.SessionPRRecordMismatch},
		{"empty comment", fmt.Errorf("reply: %w", contracts.ErrEmptyComment), prFacts{}, clitext.SessionPRCommentEmpty},
		{"invalid ref", contracts.ErrInvalidRef, prFacts{}, clitext.SessionPRRefInvalid},
		{"diff path", contracts.ErrInvalidDiffPath, prFacts{value: "a.go"}, clitext.SessionPRDiffPathInvalid},
		{"diff line", contracts.ErrInvalidDiffLine, prFacts{value: "x"}, clitext.SessionPRDiffLineInvalid},
		{"diff side", contracts.ErrInvalidDiffSide, prFacts{value: "up"}, clitext.SessionPRDiffSideInvalid},
		{"head moved", contracts.ErrHeadMoved, numbered, clitext.SessionPRHeadMoved},
		{"review body", contracts.ErrReviewBodyRequired, numbered, clitext.SessionPRReviewBodyRequired},
		{"write refused", fmt.Errorf("review: %w", contracts.ErrForgeWriteRefused), numbered, clitext.SessionPRWriteRefused},
		{"merge refused", &contracts.ForgeMergeRefusedError{State: contracts.MergeStateConflicting}, numbered, clitext.SessionPRMergeRefused},
		{"origin without remote", prOriginError{dir: "/repo", cause: errPRNoOrigin}, prFacts{}, clitext.SessionPRNoOrigin},
		{"origin invalid", prOriginError{dir: "/repo", cause: fmt.Errorf("parse: %w", contracts.ErrInvalidRepoRef)}, prFacts{}, clitext.SessionPROriginInvalid},
		{"origin read", prOriginError{dir: "/repo", cause: errors.New("unreadable")}, prFacts{}, clitext.SessionPROriginRead},
		{"no base", errPRNoBase, prFacts{}, clitext.SessionPRNoBase},
		{"wrong host", contracts.ErrForgeWrongHost, prFacts{}, clitext.SessionPRWrongHost},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := p.faultError(i18n.French, tc.err, tc.facts)
			loc, ok := errors.AsType[*localized.Error](got)
			if !ok {
				t.Fatalf("faultError(%v) = %T, want a localized error", tc.err, got)
			}
			if loc.Key() != tc.want {
				t.Fatalf("faultError(%v) key = %q, want %q", tc.err, loc.Key(), tc.want)
			}
		})
	}
}

func TestSessionPRFaultsNeedTheNumberForTheirFieldsAndFallBackWithout(t *testing.T) {
	p := sessionPRs{messages: clitext.NewMessages()}
	got := p.faultError(i18n.French, contracts.ErrHeadMoved, prFacts{})
	loc, ok := errors.AsType[*localized.Error](got)
	if !ok || loc.Key() != clitext.SessionPRFailed {
		t.Fatalf("a head move without a pull request number = %v, want the generic fallback", got)
	}
}

func TestSessionPRFaultsFallBackLocalizedForAnUnknownError(t *testing.T) {
	p := sessionPRs{messages: clitext.NewMessages()}
	cause := errors.New("not a relative path inside the repository")
	got := p.faultError(i18n.French, cause, prFacts{})
	loc, ok := errors.AsType[*localized.Error](got)
	if !ok {
		t.Fatalf("faultError(unknown) = %T, want a localized error", got)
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
	p := sessionPRs{messages: clitext.NewMessages()}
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
			assertGitRefusalRendersInFrench(t, p, refusal)
		})
	}
}

func assertGitRefusalRendersInFrench(t *testing.T, p sessionPRs, refusal error) {
	t.Helper()
	wrapped := fmt.Errorf("pull request: %w", refusal)
	got := p.faultError(i18n.French, wrapped, prFacts{})
	loc, ok := errors.AsType[*localized.Error](got)
	if !ok || loc.Key() != clitext.SessionPRFailed {
		t.Fatalf("faultError(%T) = %v, want the localized failure key", refusal, got)
	}
	_, local, found := p.messages.GitRefusal(i18n.French, wrapped)
	if !found {
		t.Fatalf("GitRefusal(fr, %T) not found", refusal)
	}
	french, err := loc.Render(i18n.French)
	if err != nil {
		t.Fatalf("Render(fr) error = %v", err)
	}
	if !strings.Contains(french, local) || strings.Contains(french, refusal.Error()) {
		t.Fatalf("Render(fr) = %q, want the French refusal %q and no English %q", french, local, refusal.Error())
	}
	shown := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, got)
	if strings.Contains(shown.Error(), refusal.Error()) || !strings.Contains(shown.Error(), local) {
		t.Fatalf("localizeHostError(fr) = %q, want the French refusal without the English one", shown.Error())
	}
}

func TestSessionPRFaultsTakeTheFirstTableEntryOfAWrappedChain(t *testing.T) {
	p := sessionPRs{messages: clitext.NewMessages()}
	cases := []struct {
		name string
		err  error
	}{
		{"joined forge and repository refusal", errors.Join(contracts.ErrForgeNotFound, contracts.ErrInvalidRef)},
		{"joined repository then forge", errors.Join(contracts.ErrInvalidRef, contracts.ErrForgeNotFound)},
		{"wrapped twice", fmt.Errorf("%w: %w", contracts.ErrInvalidRef, contracts.ErrForgeNotFound)},
		{"forge with a git refusal", errors.Join(gitenv.UnknownVerbError{Verb: "future-verb"}, contracts.ErrForgeNotFound)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := p.faultError(i18n.French, tc.err, prFacts{})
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
