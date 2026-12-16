package host

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/usage"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/Herrscherd/herrscher/internal/filelock"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
	"github.com/Herrscherd/herrscher/core/localized"
)

type localizedHostError struct {
	text  string
	cause error
}

func (e localizedHostError) Error() string { return e.text }

func (e localizedHostError) Unwrap() error { return e.cause }

func (localizedHostError) Phrased() {}

type sentinelPhrase struct {
	key      clitext.Key
	original string
	params   clitext.Params
}

type externalSentinel struct {
	sentinel error
	key      clitext.Key
}

func externalSentinels() []externalSentinel {
	return []externalSentinel{
		{contracts.ErrPeerAbsent, clitext.HostFaultPeerAbsent},
		{contracts.ErrPeerNotPermitted, clitext.HostFaultPeerNotPermitted},
		{config.ErrKeysVaultName, clitext.HostFaultKeysVaultName},
		{filelock.ErrNotOwned, clitext.HostFaultLockNotOwned},
		{filelock.ErrSymlink, clitext.HostFaultLockSymlink},
		{filelock.ErrUnsupportedPlatform, clitext.HostFaultLockUnsupportedPlatform},
		{keyproxy.ErrKeyVault, clitext.HostFaultKeyVault},
		{supervisor.ErrStillStopping, clitext.HostFaultStillStopping},
		{usage.ErrEmptyValue, clitext.HostFaultUsageEmptyValue},
		{vault.ErrBadName, clitext.HostFaultVaultBadName},
		{vault.ErrBadRecipient, clitext.HostFaultVaultBadRecipient},
		{vault.ErrEmptySecret, clitext.HostFaultVaultEmptySecret},
		{vault.ErrExportExists, clitext.HostFaultVaultExportExists},
		{vault.ErrExportTooLarge, clitext.HostFaultVaultExportTooLarge},
		{vault.ErrExportWrite, clitext.HostFaultVaultExportWrite},
		{vault.ErrKeyAbsent, clitext.HostFaultVaultKeyAbsent},
		{vault.ErrKeyEncoding, clitext.HostFaultVaultKeyEncoding},
		{vault.ErrKeyFileOpen, clitext.HostFaultVaultKeyFileOpen},
		{vault.ErrKeyLength, clitext.HostFaultVaultKeyLength},
		{vault.ErrKeyNotRegular, clitext.HostFaultVaultKeyNotRegular},
		{vault.ErrKeyringTimeout, clitext.HostFaultVaultKeyringTimeout},
		{vault.ErrLocked, clitext.HostFaultVaultLocked},
		{vault.ErrNotFound, clitext.HostFaultVaultNotFound},
		{vault.ErrNothingToRotate, clitext.HostFaultVaultNothingToRotate},
		{vault.ErrNotPostQuantum, clitext.HostFaultVaultNotPostQuantum},
		{vault.ErrUnknownVersion, clitext.HostFaultVaultUnknownVersion},
		{vault.ErrWriteInProgress, clitext.HostFaultVaultWriteInProgress},
	}
}

func externalSentinelPhrases(err error) []sentinelPhrase {
	var phrases []sentinelPhrase
	for _, external := range externalSentinels() {
		if errors.Is(err, external.sentinel) {
			phrases = append(phrases, sentinelPhrase{external.key, external.sentinel.Error(), nil})
		}
	}
	return phrases
}

func sentinelPhrases(err error) []sentinelPhrase {
	var phrases []sentinelPhrase
	for _, sentinel := range slices.Concat(localized.Sentinels(err), stateFaultSentinels(err)) {
		phrases = append(phrases, sentinelPhrase{sentinel.Key(), sentinel.Error(), sentinelParams(sentinel.Key())})
	}
	return append(phrases, externalSentinelPhrases(err)...)
}

func sentinelParams(key clitext.Key) clitext.Params {
	switch key {
	case clitext.HostFaultRiskUnreadable:
		return clitext.Params{clitext.ParamChoices: clitext.Choices(riskNames())}
	case clitext.HostFaultWhatInvalid:
		return clitext.Params{clitext.ParamChoices: clitext.Choices(whatValues())}
	case clitext.HostErrUnsupportedLang:
		return clitext.Params{clitext.ParamChoices: clitext.Choices(language.Settings())}
	case clitext.HostFaultConnectionRequestLevel, clitext.HostFaultConnectionShareLevel:
		return clitext.Params{clitext.ParamChoices: clitext.Choices(connectionLevelNames())}
	}
	return nil
}

func oauthSignInKeys() []clitext.Key {
	return []clitext.Key{
		clitext.HostFaultOAuthReconnect,
		clitext.HostFaultOAuthNoTokens,
		clitext.HostFaultOAuthLate,
		clitext.HostFaultOAuthRefused,
		clitext.HostFaultOAuthUnavailable,
		clitext.HostFaultOAuthUnnamed,
		clitext.HostFaultOAuthNeedsSignIn,
		clitext.HostFaultOAuthLoopback,
		clitext.HostFaultOAuthBusy,
		clitext.HostFaultOAuthTokensBusy,
		clitext.HostFaultRemoveAgain,
		clitext.HostFaultOAuthNameBusy,
		clitext.HostFaultOAuthClientID,
	}
}

// OAuthSignInKey returns the catalog key of a failure of a browser sign in, and false when err is none of them.
func OAuthSignInKey(err error) (clitext.Key, bool) {
	oauthKeys := oauthSignInKeys()
	for _, sentinel := range localized.Sentinels(err) {
		if slices.Contains(oauthKeys, sentinel.Key()) {
			return sentinel.Key(), true
		}
	}
	return "", false
}

func localizeHostError(messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, err error) error {
	if err == nil {
		return nil
	}
	resolved := i18n.Resolve(lang)
	if stateText, ok := storedInstanceText(cliMessages, resolved, err); ok {
		return localizedHostError{text: stateText, cause: err}
	}
	if personText, ok := approvalPersonText(cliMessages, resolved, err); ok {
		return localizedHostError{text: personText, cause: err}
	}
	if refusedText, ok := authzRefusalText(cliMessages, resolved, err); ok {
		return localizedHostError{text: refusedText, cause: err}
	}
	if moveText, ok := localizedMoveError(messages, cliMessages, resolved, err); ok {
		return localizedHostError{text: moveText, cause: err}
	}
	if clashText, ok := contributedClashText(messages, resolved, err); ok {
		return localizedHostError{text: clashText, cause: err}
	}
	return localizeResolvedHostError(messages, cliMessages, resolved, err)
}

func contributedClashText(messages *hostMessages, lang i18n.Language, err error) (string, bool) {
	clash, found := errors.AsType[*cli.ContributedClashError](err)
	if !found {
		return "", false
	}
	return messages.text(lang, msgRegistryClash, map[string]any{pathParam: strings.Join(clash.Path, " "), "Existing": strings.Join(clash.Existing, " ")}), true
}

func localizeResolvedHostError(messages *hostMessages, cliMessages *clitext.Messages, resolved i18n.Language, err error) error {
	text := errorTextIn(messages, resolved, err)
	isLocal := isLocalized(err)
	translated := false
	for _, phraseOf := range [...]func(*clitext.Messages, i18n.Language, error) (string, string, bool){symlinkPhrase, tailscaleTimeoutPhrase, tlsHalfConfiguredPhrase, tlsCAFilePhrase, turnIDPhrase} {
		if phrase, original, ok := phraseOf(cliMessages, resolved, err); ok {
			text = strings.Replace(text, original, phrase, 1)
			translated = true
		}
	}
	for _, known := range sentinelPhrases(err) {
		phrase, textErr := cliMessages.Text(resolved, known.key, known.params)
		if textErr != nil {
			continue
		}
		text = strings.Replace(text, known.original, phrase, 1)
		translated = true
	}
	if !translated && !isLocal {
		return err
	}
	return localizedHostError{text: text, cause: err}
}

func symlinkPhrase(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, string, bool) {
	linkErr, found := errors.AsType[*agent.SymlinkedFileError](err)
	if !found {
		return "", "", false
	}
	phrase, textErr := cliMessages.Text(lang, clitext.HostErrMaterializeSymlink, clitext.Params{clitext.ParamPath: linkErr.Path})
	if textErr != nil {
		return "", "", false
	}
	return phrase, linkErr.Error(), true
}

func turnIDPhrase(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, string, bool) {
	turnErr, found := errors.AsType[*TurnIDError](err)
	if !found {
		return "", "", false
	}
	phrase, textErr := cliMessages.Text(lang, turnErr.key, turnErr.params)
	if textErr != nil {
		return "", "", false
	}
	return phrase, turnErr.Error(), true
}

func tlsHalfConfiguredPhrase(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, string, bool) {
	half, found := errors.AsType[*transport.TLSHalfConfiguredError](err)
	if !found {
		return "", "", false
	}
	phrase, textErr := cliMessages.Text(lang, clitext.HostFaultTLSPartial, clitext.Params{clitext.ParamSettings: strings.Join(half.Missing, ", ")})
	if textErr != nil {
		return "", "", false
	}
	return phrase, half.Error(), true
}

func tlsCAFilePhrase(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, string, bool) {
	caErr, found := errors.AsType[*transport.CAFileError](err)
	if !found {
		return "", "", false
	}
	phrase, textErr := cliMessages.Text(lang, clitext.HostFaultTLSCAFile, clitext.Params{clitext.ParamFile: caErr.File})
	if textErr != nil {
		return "", "", false
	}
	return phrase, caErr.Error(), true
}

func tailscaleTimeoutPhrase(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, string, bool) {
	timeout, found := errors.AsType[*tailscale.TimeoutError](err)
	if !found {
		return "", "", false
	}
	phrase, textErr := cliMessages.Text(lang, clitext.DeviceFaultTailscaleTimeout, clitext.Params{clitext.ParamDuration: clitext.FormatDuration(lang, timeout.After)})
	if textErr != nil {
		return "", "", false
	}
	return phrase, tailscale.ErrTimeout.Error(), true
}

func localizeCommandErrors(messages *hostMessages, cliMessages *clitext.Messages, reg *cli.Registry, store *state.State, live *operatorLanguage) {
	reg.Intercept(nil, func(_ contracts.Cmd, next cli.Runner) cli.Runner {
		return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			res, err := next(ctx, input)
			return res, localizeHostError(messages, cliMessages, commandErrorLanguage(store, live.Get(), input), err)
		}
	})
}

func commandErrorLanguage(store *state.State, operator i18n.Language, input contracts.Input) i18n.Language {
	name := input.Get(paramName)
	if name == "" {
		return operator
	}
	return namedSessionLanguage(store, name, operator)
}
