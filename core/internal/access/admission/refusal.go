// Package admission decides whether a caller may run a command, and says why when it may not.
package admission

import (
	"errors"
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrIdentityUnlinked refuses a caller that acts for no person.
	ErrIdentityUnlinked = localized.NewSentinel(clitext.HostFaultIdentityUnlinked, "herrscher: this identity is not linked to a person, so it acts for nobody; link it with `herrscher person link <person> <identity>`")
	// ErrScopedAnswerRole refuses a standing answer to a caller whose role is too low for it.
	ErrScopedAnswerRole = localized.NewSentinel(clitext.FaultScopedAnswerRole, "a standing answer, with --always or --session, needs the owner or the operator role")
	// ErrHumanAnswerRole refuses the answer to a request that belongs to the owner.
	ErrHumanAnswerRole = localized.NewSentinel(clitext.FaultHumanAnswerRole, "a request about herrscher's devices or roles is answered by the owner only")
)

// PersonError refuses an answer to an approval asked of someone else.
type PersonError struct {
	Person string
}

func (e *PersonError) Error() string {
	return "this approval is addressed to " + e.Person + "; only an owner, or an operator or device linked to " + e.Person + ", may answer it"
}

// Phrase writes the refusal in lang.
func (e *PersonError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.HostFaultApprovalPerson, clitext.Params{clitext.ParamPerson: e.Person})
}

// DeniedError refuses a command, for a reason in words, for a cause that says it in every language, or for a rule on the caller's role.
type DeniedError struct {
	Reason  string
	Cause   error
	Refusal authz.Refusal
}

// Denied refuses a command for a reason in words.
func Denied(reason string) error {
	return &DeniedError{Reason: reason}
}

// DeniedBecause refuses a command for cause.
func DeniedBecause(cause error) error {
	return &DeniedError{Cause: cause}
}

func (e *DeniedError) Error() string {
	if e.Reason != "" {
		return e.Reason
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "herrscher: `" + e.Refusal.Verb + "` is refused"
}

func (e *DeniedError) Unwrap() error {
	return e.Cause
}

// Phrase writes the refusal in lang.
func (e *DeniedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if e.Reason != "" {
		return e.Reason
	}
	if e.Cause != nil {
		return causePhrase(messages, lang, e.Cause)
	}
	key, params, known := refusalMessage(e.Refusal)
	if !known {
		return e.Error()
	}
	return messages.Line(lang, key, params)
}

func causePhrase(messages *clitext.Messages, lang i18n.Language, cause error) string {
	if text, translated := messages.ErrorText(lang, cause); translated {
		return text
	}
	return cause.Error()
}

// UnknownRefusalError reports a command that declares a refusal nobody knows.
type UnknownRefusalError struct {
	Path string
	Key  string
}

func (e *UnknownRefusalError) Error() string {
	return fmt.Sprintf("the command %s declares the role refusal %s, which names no known refusal", e.Path, e.Key)
}

// MessageKey names the sentence of the fault.
func (e *UnknownRefusalError) MessageKey() clitext.Key {
	return clitext.HostFaultUnknownRoleRefusal
}

// MessageParams returns what the sentence of the fault names.
func (e *UnknownRefusalError) MessageParams() map[string]any {
	return map[string]any{clitext.ParamCommand: e.Path, clitext.ParamName: e.Key}
}

func isDenied(err error) bool {
	_, denied := errors.AsType[*DeniedError](err)
	return denied
}

func isForSomeoneElse(err error) bool {
	_, other := errors.AsType[*PersonError](err)
	return other
}
