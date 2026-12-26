package account

import (
	"errors"
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrConversation reports a conversation that cannot follow its session to another account.
	ErrConversation = localized.NewSentinel(clitext.HostFaultConversationAccount, "the session has a conversation under another account: rerun with fresh to start a new conversation, or cancel")
	// ErrBackendMissing reports a session whose backend command is not on this machine.
	ErrBackendMissing = localized.NewSentinel(clitext.HostFaultBackendCLIMissing, "the backend command of the session is not installed on this machine: install it, then retry")
	// ErrAbsentThere reports an account the other machine does not have.
	ErrAbsentThere = localized.NewSentinel(clitext.HostFaultRemoteProfileAbsent, "the account is not set up on the other machine: create it there and sign in, then retry")
	// ErrHostFailed reports another machine that did not complete the change.
	ErrHostFailed = localized.NewSentinel(clitext.HostFaultRemoteAccount, "the other machine did not complete the account change, so the session is unchanged: check that the host is reachable and that its herrscher is installed, then retry")
	// ErrSavedWithoutRestart reports a recorded change whose bridge did not restart.
	ErrSavedWithoutRestart = localized.NewSentinel(clitext.HostFaultAccountSavedRestart, "the account is already recorded, but the bridge did not restart: rerun the same command to retry the restart")
	// ErrBadName reports an account name that is not a plain name.
	ErrBadName = localized.NewSentinel(clitext.HostFaultAccountBadValue, "the account name is not a plain name: choose another account")
)

// AbsentError reports an account a host does not have. It names the command that signs it in there.
type AbsentError struct {
	Vendor string
	Name   string
	Host   string
}

func (e *AbsentError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the refusal in lang, with the command ready to paste.
func (e *AbsentError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.HostFaultHostAccount, clitext.Params{
		clitext.ParamVendor: shellquote.Word(e.Vendor),
		clitext.ParamName:   shellquote.Word(e.Name),
		clitext.ParamHost:   shellquote.Word(e.Host),
	})
}

func (e *AbsentError) Unwrap() error { return ErrAbsentThere }

func hostFault(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sessionmove.ErrProfileUnavailable):
		return ErrAbsentThere
	case errors.Is(err, sessionmove.ErrBadValue):
		return ErrBadName
	case errors.Is(err, conversation.ErrUnsupported):
		return fmt.Errorf("%w: %w", ErrConversation, err)
	}
	return fmt.Errorf("%w: %w", ErrHostFailed, err)
}
