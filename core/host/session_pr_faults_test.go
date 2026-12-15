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

func TestReviewVerbsStayRefusedToAnAgentOnItsOwnSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "release"}}, nil)
	operatorOnly := [][]string{
		{"session", "pr", "approve"},
		{"session", "pr", "request-changes"},
		{"session", "pr", "merge"},
	}
	h := authzHub(t, st, operatorOnly...)
	ctx := withSessionPrincipal(t.Context(), "revue")
	for _, verb := range operatorOnly {
		own := append(append([]string{}, verb...), "--name", "revue")
		if _, err := h.authorize(ctx, own); err == nil {
			t.Fatalf("an agent was admitted to %v on its own session: approve, request-changes and merge belong to the operator", verb)
		}
		if _, err := h.authorize(WithLocalOperator(t.Context()), own); err != nil {
			t.Fatalf("the operator socket was refused %v: %v", verb, err)
		}
	}
}
