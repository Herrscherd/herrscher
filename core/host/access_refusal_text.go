package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errAccessRefusalTextUnavailable = localized.NewSentinel(clitext.HostFaultAccessRefusalTextUnavailable, "access refusal text is empty or absent")

func needsRoleRefusals() []error {
	return []error{errScopedAnswerRole, errDeviceNeedsRoles, errPersonNeedsOperator, errConnectionNeedsOperator}
}

func ownerOrLocalRefusals() []error {
	return []error{errHumanAnswerRole, errRoleNeedsLocal}
}

type unknownRoleRefusalError struct {
	Path string
	Key  string
}

func (e *unknownRoleRefusalError) Error() string {
	return fmt.Sprintf("the command %s declares the role refusal %s, which names no known refusal", e.Path, e.Key)
}

func (e *unknownRoleRefusalError) MessageKey() clitext.Key {
	return clitext.HostFaultUnknownRoleRefusal
}

func (e *unknownRoleRefusalError) MessageParams() map[string]any {
	return map[string]any{clitext.ParamCommand: e.Path, clitext.ParamName: e.Key}
}

func roleRefusalOf(key string) error {
	for _, refusal := range slices.Concat(needsRoleRefusals(), ownerOrLocalRefusals()) {
		if keyed, ok := errors.AsType[localized.SentinelError](refusal); ok && string(keyed.Key()) == key {
			return refusal
		}
	}
	return nil
}

func checkRoleRefusals(reg *cli.Registry) error {
	var unknown []error
	commands := reg.Commands()
	for index := range commands {
		path := commands[index].Path
		facts, mounted := reg.Index().Mounted(path)
		if !mounted || facts.RoleRefusal == "" {
			continue
		}
		if roleRefusalOf(facts.RoleRefusal) == nil {
			unknown = append(unknown, &unknownRoleRefusalError{Path: strings.Join(path, " "), Key: facts.RoleRefusal})
		}
	}
	return errors.Join(unknown...)
}

func accessRefusalSentinels() []error {
	return slices.Concat([]error{errIdentityUnlinked, errVerbUndeclared}, needsRoleRefusals(), ownerOrLocalRefusals())
}

func matchesAny(err error, sentinels []error) bool {
	return slices.ContainsFunc(sentinels, func(sentinel error) bool { return errors.Is(err, sentinel) })
}

type accessRefusalAttempt struct {
	lang i18n.Language
	key  messageKey
}

func (h *hub) accessRefused(ctx context.Context, session string, err error) error {
	if err == nil || !isAccessRefusal(err) || !isChatPrincipal(ctx) {
		return err
	}
	return h.chatRefusal(ctx, session, accessRefusalKey(err), err)
}

func (h *hub) chatRefusal(ctx context.Context, session string, key messageKey, cause error) error {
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

func accessRefusalKey(err error) messageKey {
	if errors.Is(err, errIdentityUnlinked) {
		return msgAccessRefusalIdentityUnlinked
	}
	if matchesAny(err, needsRoleRefusals()) {
		return msgAccessRefusalNeedsRole
	}
	denied, found := errors.AsType[*accessDeniedError](err)
	if !found || denied.Reason != "" {
		return msgAccessRefusalGeneric
	}
	if denied.Refusal.Kind == authz.RefusalOtherPerson {
		return msgAccessRefusalOtherPerson
	}
	if denied.Refusal.Kind == authz.RefusalNeedsRole {
		return msgAccessRefusalNeedsRole
	}
	return msgAccessRefusalGeneric
}

func accessRefusalText(messages *hostMessages, lang i18n.Language, key messageKey) (string, error) {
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

func accessRefusalAttempts(lang i18n.Language, key messageKey) []accessRefusalAttempt {
	lang = language.Effective(lang)
	attempts := []accessRefusalAttempt{
		{lang: lang, key: key},
		{lang: lang, key: msgAccessRefusalGeneric},
		{lang: i18n.English, key: msgAccessRefusalGeneric},
	}
	return slices.Compact(attempts)
}
