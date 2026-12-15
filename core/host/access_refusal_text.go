package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	accessRefusedOtherPersonKey = "access.refusal.other_person"
	accessRefusedNeedsRoleKey   = "access.refusal.needs_role"
	accessRefusedUnlinkedKey    = "access.refusal.identity_unlinked"
	accessRefusedGenericKey     = "access.refusal.generic"
	accessRefusedNameTakenKey   = "access.refusal.name_taken"
)

var errAccessRefusalTextUnavailable = localized.NewSentinel(clitext.HostFaultAccessRefusalTextUnavailable, "access refusal text is empty or absent")

func needsRoleRefusals() []error {
	return []error{errScopedAnswerRole, errDeviceNeedsRoles, errPersonNeedsOperator, errConnectionNeedsOperator}
}

func ownerOrLocalRefusals() []error {
	return []error{errHumanAnswerRole, errRoleNeedsLocal}
}

func matchesAny(err error, sentinels []error) bool {
	return slices.ContainsFunc(sentinels, func(sentinel error) bool { return errors.Is(err, sentinel) })
}

type accessRefusalAttempt struct {
	lang i18n.Language
	key  clitext.Key
}

func (h *hub) accessRefused(ctx context.Context, session string, err error) error {
	if err == nil || !isAccessRefusal(err) || !isChatPrincipal(ctx) {
		return err
	}
	return h.chatRefusal(ctx, session, accessRefusalKey(err), err)
}

func (h *hub) chatRefusal(ctx context.Context, session string, key clitext.Key, cause error) error {
	principal := principalOf(ctx).ID
	lang := h.sessionLanguageSource(session)()
	reason, renderErr := accessRefusalText(h.messages, lang, key)
	if renderErr != nil {
		slog.Warn("chat access refusal not converted: no reason renders", "session", session, "principal", principal, "cause", cause, "err", renderErr)
		unavailable := localizeHostError(h.messages, h.cliMessages, lang, errAccessRefusalTextUnavailable)
		return localizedHostError{text: unavailable.Error(), cause: cause}
	}
	slog.Info("chat access refused", "session", session, "principal", principal, "err", cause)
	return refusedAccessError{notice: contracts.AccessRefused(reason), cause: cause}
}

func accessRefusalKey(err error) clitext.Key {
	if errors.Is(err, errIdentityUnlinked) {
		return accessRefusedUnlinkedKey
	}
	if matchesAny(err, needsRoleRefusals()) {
		return accessRefusedNeedsRoleKey
	}
	denied, found := errors.AsType[*accessDeniedError](err)
	if !found || denied.Reason != "" {
		return accessRefusedGenericKey
	}
	if denied.Refusal.Kind == authz.RefusalOtherPerson {
		return accessRefusedOtherPersonKey
	}
	if denied.Refusal.Kind == authz.RefusalNeedsRole {
		return accessRefusedNeedsRoleKey
	}
	return accessRefusedGenericKey
}

func accessRefusalText(messages *hostMessages, lang i18n.Language, key clitext.Key) (string, error) {
	var failures []error
	for _, attempt := range accessRefusalAttempts(lang, key) {
		text, err := messages.plain(attempt.lang, attempt.key)
		if err == nil {
			return text, nil
		}
		failures = append(failures, fmt.Errorf("%s/%s: %w", attempt.key, attempt.lang.String(), err))
	}
	return "", errors.Join(failures...)
}

func accessRefusalAttempts(lang i18n.Language, key clitext.Key) []accessRefusalAttempt {
	lang = language.Effective(lang)
	attempts := []accessRefusalAttempt{
		{lang: lang, key: key},
		{lang: lang, key: accessRefusedGenericKey},
		{lang: i18n.English, key: accessRefusedGenericKey},
	}
	return slices.Compact(attempts)
}
