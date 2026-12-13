package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const (
	accessRefusedOtherPersonKey = "access.refusal.other_person"
	accessRefusedNeedsRoleKey   = "access.refusal.needs_role"
	accessRefusedUnlinkedKey    = "access.refusal.identity_unlinked"
	accessRefusedGenericKey     = "access.refusal.generic"
)

var errAccessRefusalTextUnavailable = errors.New("access refusal text is empty or absent")

type accessRefusalAttempt struct {
	lang i18n.Language
	key  string
}

func (h *hub) accessRefused(ctx context.Context, session string, err error) error {
	if err == nil || !isAccessRefusal(err) {
		return err
	}
	principal := principalOf(ctx).ID
	lang := h.sessionLanguageSource(session)()
	reason, renderErr := accessRefusalText(h.messages, lang, accessRefusalKey(err))
	if renderErr != nil {
		slog.Warn("chat access refusal not converted: no reason renders", "session", session, "principal", principal, "cause", err, "err", renderErr)
		unavailable := localizeHostError(h.messages, h.cliMessages, lang, errAccessRefusalTextUnavailable)
		return localizedHostError{text: unavailable.Error(), cause: err}
	}
	slog.Info("chat access refused", "session", session, "principal", principal, "err", err)
	return refusedAccessError{notice: contracts.AccessRefused(reason), cause: err}
}

func accessRefusalKey(err error) string {
	if errors.Is(err, errIdentityUnlinked) {
		return accessRefusedUnlinkedKey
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

func accessRefusalText(messages *hostMessages, lang i18n.Language, key string) (string, error) {
	var failures []error
	for _, attempt := range accessRefusalAttempts(lang, key) {
		text, err := messages.plain(attempt.lang, attempt.key)
		if err == nil {
			return text, nil
		}
		failures = append(failures, fmt.Errorf("%s in %s: %w", attempt.key, attempt.lang.String(), err))
	}
	return "", errors.Join(failures...)
}

func accessRefusalAttempts(lang i18n.Language, key string) []accessRefusalAttempt {
	lang = effectiveLanguage(lang)
	attempts := []accessRefusalAttempt{
		{lang: lang, key: key},
		{lang: lang, key: accessRefusedGenericKey},
		{lang: i18n.English, key: accessRefusedGenericKey},
	}
	return slices.Compact(attempts)
}
