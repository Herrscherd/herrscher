package host

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func TestErrorsIsSurvivesATypedNilResolveError(t *testing.T) {
	var nilRemote *memorylink.ResolveError
	var err error = nilRemote
	if errors.Is(err, errors.New("cible")) {
		t.Fatal("a typed nil memorylink.ResolveError matched a foreign target")
	}
	if errors.Is(fmt.Errorf("contexte: %w", err), errors.New("cible")) {
		t.Fatal("a typed nil memorylink.ResolveError inside a wrap matched a foreign target")
	}
}

func typedNilLocalizables() []error {
	return []error{
		(*localized.Error)(nil),
		(*memorylink.ResolveError)(nil),
	}
}

func TestErrorsIsSurvivesEveryLocalizableTypedNil(t *testing.T) {
	owner := clitext.NewMessages()
	foreign := errors.New("cible")
	params := map[string]any{clitext.ParamName: "digest"}
	plainWrap := owner.CausedFailure(i18n.English, errors.New("<nil>"), clitext.WarnSessionStart, params)
	for _, typedNil := range typedNilLocalizables() {
		wrapped := owner.CausedFailure(i18n.English, typedNil, clitext.WarnSessionStart, params)
		assertTypedNilMatchesNothing(t, typedNil, wrapped, foreign)
		for _, lang := range []i18n.Language{i18n.French, i18n.English} {
			assertTypedNilRendersAsNilText(t, owner, lang, typedNil, wrapped, plainWrap)
		}
	}
}

func assertTypedNilMatchesNothing(t *testing.T, typedNil, wrapped, foreign error) {
	t.Helper()
	if errors.Is(typedNil, foreign) {
		t.Fatalf("a typed nil %T matched a foreign target", typedNil)
	}
	if errors.Is(fmt.Errorf("contexte: %w", typedNil), foreign) {
		t.Fatalf("a typed nil %T inside a %%w wrap matched a foreign target", typedNil)
	}
	if errors.Is(wrapped, foreign) {
		t.Fatalf("a typed nil %T inside a host wrap matched a foreign target", typedNil)
	}
}

func assertTypedNilRendersAsNilText(t *testing.T, owner *clitext.Messages, lang i18n.Language, typedNil, wrapped, plainWrap error) {
	t.Helper()
	if got, want := errortext.Localize(owner, lang, typedNil).Error(), "<nil>"; got != want {
		t.Fatalf("a bare typed nil %T rendered %q in %v, want %q", typedNil, got, lang, want)
	}
	if got, want := errortext.Localize(owner, lang, fmt.Errorf("contexte: %w", typedNil)).Error(), "contexte: <nil>"; got != want {
		t.Fatalf("a typed nil %T under %%w rendered %q in %v, want %q", typedNil, got, lang, want)
	}
	if got, want := errortext.Localize(owner, lang, errors.Join(errors.New("a"), typedNil)).Error(), "a\n<nil>"; got != want {
		t.Fatalf("a typed nil %T under errors.Join rendered %q in %v, want %q", typedNil, got, lang, want)
	}
	if got, want := errortext.Localize(owner, lang, wrapped).Error(), errortext.Localize(owner, lang, plainWrap).Error(); got != want {
		t.Fatalf("a typed nil %T in a host wrap rendered %q in %v, want %q", typedNil, got, lang, want)
	}
}

func TestLocalizeHostErrorTranslatesASentinelBesideATypedNil(t *testing.T) {
	owner := clitext.NewMessages()
	var nilWrap *localized.Error
	err := errors.Join(fmt.Errorf("a: %w", presence.ErrClosed), nilWrap)
	if got, want := errortext.Localize(owner, i18n.French, err).Error(), "a: le démon s'arrête et ne démarre plus de session\n<nil>"; got != want {
		t.Fatalf("a sentinel beside a typed nil rendered %q in French, want %q", got, want)
	}
	if got, want := errortext.Localize(owner, i18n.English, err).Error(), "a: the daemon is shutting down and starts no session\n<nil>"; got != want {
		t.Fatalf("a sentinel beside a typed nil rendered %q in English, want %q", got, want)
	}
}

func TestSessionlessOperatorFrenchReachesTheWrappedMessage(t *testing.T) {
	live := newOperatorLanguage(i18n.French)
	busy := clitext.Failure(i18n.English, rewind.ErrTurnInFlight, clitext.SessionTurnInFlight, clitext.Params{clitext.ParamName: "alpha"})
	got := errortext.Localize(clitext.NewMessages(), commandErrorLanguage(nil, live.Get(), contracts.Input{}, paramName), busy).Error()
	want := `la session "alpha" a un tour en cours : interrompez-le (échap) avant de revenir en arrière`
	if got != want {
		t.Fatalf("sessionless fr operator got %q, want %q", got, want)
	}
	wrapped := fmt.Errorf("commande refusée: %w", busy)
	gotWrapped := errortext.Localize(clitext.NewMessages(), commandErrorLanguage(nil, live.Get(), contracts.Input{}, paramName), wrapped).Error()
	wantWrapped := "commande refusée: " + want
	if gotWrapped != wantWrapped {
		t.Fatalf("fmt-wrapped sessionless fr operator got %q, want %q", gotWrapped, wantWrapped)
	}
}

func TestModelErrorsRenderInFrench(t *testing.T) {
	messages := clitext.NewMessages()
	mismatch := &modelcatalog.BackendMismatchError{Model: "gum-mini", Owner: "cedar", Requested: "banyan"}
	if got := errortext.Of(messages, i18n.French, mismatch); !strings.Contains(got, "le modèle « gum-mini » appartient au backend « cedar »") {
		t.Fatalf("French mismatch error = %q", got)
	}
	if got := errortext.Of(messages, i18n.English, mismatch); got != mismatch.Error() {
		t.Fatalf("English mismatch error = %q, want %q", got, mismatch.Error())
	}
	unknown := &modelcatalog.UnknownModelError{Model: "nope", Policy: "gateway-only"}
	if got := errortext.Of(messages, i18n.French, unknown); !strings.Contains(got, "modèle inconnu « nope »") {
		t.Fatalf("French unknown model error = %q", got)
	}
	if got := errortext.Of(messages, i18n.English, unknown); got != unknown.Error() {
		t.Fatalf("English unknown model error = %q, want %q", got, unknown.Error())
	}
}

func TestWorktreeFailureReachesTheFrenchOperatorInFrench(t *testing.T) {
	failure := worktree.NewFailure(clitext.NewMessages(), clitext.WorktreeRemoteMaterialize, clitext.Params{clitext.ParamWhere: "me@h"}, errors.New("boom"))
	got := errortext.Localize(clitext.NewMessages(), i18n.French, fmt.Errorf("installer: %w", failure)).Error()
	if want := "installer: matérialisation sur me@h : boom"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if english := errortext.Localize(clitext.NewMessages(), i18n.English, failure).Error(); english != "materialize on me@h: boom" {
		t.Fatalf("english = %q", english)
	}
}
