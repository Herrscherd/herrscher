package host

import (
	"context"
	"errors"
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/localized"
)

func TestKnownCompactFailureNamesEachCause(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		reason string
	}{
		{name: "bridge closed", err: fmt.Errorf("stage: %w", errBridgeGone), reason: eventwire.CompactReasonBridgeGone},
		{name: "no compactor factory", err: errNoCompactorFactory, reason: eventwire.CompactReasonNoCompactorFactory},
		{name: "factory returned no stage", err: errNilCompactor, reason: eventwire.CompactReasonNilCompactor},
		{name: "no compactor plugin", err: errNoCompactorPlugin, reason: eventwire.CompactReasonNoCompactorPlugin},
		{name: "history port not implemented", err: fmt.Errorf("stage: %w", historywire.ErrNoHistoryEditor), reason: eventwire.CompactReasonNoHistoryPort},
		{name: "history call timed out", err: fmt.Errorf("%w: %w", errHistoryTimeout, context.DeadlineExceeded), reason: eventwire.CompactReasonHistoryTimeout},
		{name: "history too large", err: fmt.Errorf("stage: %w", historywire.ErrHistoryTooLarge), reason: eventwire.CompactReasonHistoryTooLarge},
		{name: "too many edits", err: fmt.Errorf("stage: %w", errTooManyEdits), reason: eventwire.CompactReasonTooManyEdits},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reason, known := knownCompactFailure(tt.err)
			if !known || reason != tt.reason {
				t.Fatalf("knownCompactFailure = %q, %t, want %q", reason, known, tt.reason)
			}
		})
	}
	if _, known := knownCompactFailure(errors.New("unclassified")); known {
		t.Fatal("an unclassified failure must not name a cause")
	}
}

func TestErrorsIsSurvivesATypedNilRemoteResolveError(t *testing.T) {
	var nilRemote *RemoteResolveError
	var err error = nilRemote
	if errors.Is(err, errors.New("cible")) {
		t.Fatal("a typed nil RemoteResolveError matched a foreign target")
	}
	if errors.Is(fmt.Errorf("contexte: %w", err), errors.New("cible")) {
		t.Fatal("a typed nil RemoteResolveError inside a wrap matched a foreign target")
	}
}

func typedNilLocalizables() []error {
	return []error{
		(*localized.Error)(nil),
		(*pluginKindReservedError)(nil),
		(*pluginKindClaimedError)(nil),
		(*RemoteResolveError)(nil),
		(*gatewayEnvUnsupportedError)(nil),
		(*unsafeTarMemberError)(nil),
		(*instanceIDMismatchError)(nil),
		(*remoteAccountError)(nil),
		(*orphanedSessionError)(nil),
		(*seedTimedOutError)(nil),
		(*orphanReportError)(nil),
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
	if got, want := localizeHostError(owner, clitext.NewMessages(), lang, typedNil).Error(), "<nil>"; got != want {
		t.Fatalf("a bare typed nil %T rendered %q in %v, want %q", typedNil, got, lang, want)
	}
	if got, want := localizeHostError(owner, clitext.NewMessages(), lang, fmt.Errorf("contexte: %w", typedNil)).Error(), "contexte: <nil>"; got != want {
		t.Fatalf("a typed nil %T under %%w rendered %q in %v, want %q", typedNil, got, lang, want)
	}
	if got, want := localizeHostError(owner, clitext.NewMessages(), lang, errors.Join(errors.New("a"), typedNil)).Error(), "a\n<nil>"; got != want {
		t.Fatalf("a typed nil %T under errors.Join rendered %q in %v, want %q", typedNil, got, lang, want)
	}
	if got, want := localizeHostError(owner, clitext.NewMessages(), lang, wrapped).Error(), localizeHostError(owner, clitext.NewMessages(), lang, plainWrap).Error(); got != want {
		t.Fatalf("a typed nil %T in a host wrap rendered %q in %v, want %q", typedNil, got, lang, want)
	}
}

func TestLocalizeHostErrorTranslatesASentinelBesideATypedNil(t *testing.T) {
	owner := clitext.NewMessages()
	var nilWrap *localized.Error
	err := errors.Join(fmt.Errorf("a: %w", errHubClosed), nilWrap)
	if got, want := localizeHostError(owner, clitext.NewMessages(), i18n.French, err).Error(), "a: le démon s'arrête et ne démarre plus de session\n<nil>"; got != want {
		t.Fatalf("a sentinel beside a typed nil rendered %q in French, want %q", got, want)
	}
	if got, want := localizeHostError(owner, clitext.NewMessages(), i18n.English, err).Error(), "a: the daemon is shutting down and starts no session\n<nil>"; got != want {
		t.Fatalf("a sentinel beside a typed nil rendered %q in English, want %q", got, want)
	}
}

func TestSessionlessOperatorFrenchReachesTheWrappedMessage(t *testing.T) {
	live := newOperatorLanguage(i18n.French)
	err := busyRewindError(clitext.NewMessages(), "alpha")
	got := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), commandErrorLanguage(nil, live.Get(), contracts.Input{}, paramName), err).Error()
	want := `la session "alpha" a un tour en cours : interrompez-le (échap) avant de revenir en arrière`
	if got != want {
		t.Fatalf("sessionless fr operator got %q, want %q", got, want)
	}
	wrapped := fmt.Errorf("commande refusée: %w", busyRewindError(clitext.NewMessages(), "alpha"))
	gotWrapped := localizeHostError(clitext.NewMessages(), clitext.NewMessages(), commandErrorLanguage(nil, live.Get(), contracts.Input{}, paramName), wrapped).Error()
	wantWrapped := "commande refusée: " + want
	if gotWrapped != wantWrapped {
		t.Fatalf("fmt-wrapped sessionless fr operator got %q, want %q", gotWrapped, wantWrapped)
	}
}
