package host

import (
	"errors"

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

func (h *hub) accessRefused(session string, err error) error {
	if err == nil || !isAccessRefusal(err) {
		return err
	}
	lang := h.sessionLanguageSource(session)()
	reason := accessRefusalText(h.messages, lang, accessRefusalKey(err))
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
	switch denied.Refusal.Kind {
	case authz.RefusalOtherPerson:
		return accessRefusedOtherPersonKey
	case authz.RefusalNeedsRole:
		return accessRefusedNeedsRoleKey
	case authz.RefusalNone, authz.RefusalOtherSession, authz.RefusalNoRole, authz.RefusalNoLevel,
		authz.RefusalNeverForSession, authz.RefusalSessionCreate, authz.RefusalSessionAlone, authz.RefusalSessionUnnamed:
		return accessRefusedGenericKey
	}
	return accessRefusedGenericKey
}

func accessRefusalText(messages *hostMessages, lang i18n.Language, key string) string {
	if text, ok := messages.plain(lang, key); ok {
		return text
	}
	if text, ok := messages.plain(lang, accessRefusedGenericKey); ok {
		return text
	}
	return accessRefusedGenericKey
}
