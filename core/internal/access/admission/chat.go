package admission

import (
	"context"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errReasonUnavailable = localized.NewSentinel(clitext.HostFaultAccessRefusalTextUnavailable, "access refusal text is empty or absent")

// Chat turns the refusal of someone who writes from a chat into a short reason that names no session and no person.
type Chat struct {
	Messages *clitext.Messages
	Language func(session string) i18n.Language
	Refusals Refusals
}

// FromChat reports whether ctx carries someone who writes from a chat, rather than a caller this daemon verified.
func FromChat(ctx context.Context) bool {
	return !authz.Verified(ctx) && contracts.PrincipalFrom(ctx) != ""
}

// Refused returns err as the chat of session shows it. Any other error, or any other caller, keeps it whole.
func (c Chat) Refused(ctx context.Context, session string, err error) error {
	if err == nil || !c.Refusals.Contains(err) || !FromChat(ctx) {
		return err
	}
	return c.Hidden(ctx, session, c.Refusals.ChatReason(err), err)
}

// Hidden returns the reason at key in place of the text of cause, which only the log keeps.
func (c Chat) Hidden(ctx context.Context, session string, key clitext.Key, cause error) error {
	principal := authz.PrincipalFrom(ctx).ID
	lang := c.Language(session)
	reason, renderErr := c.Messages.Text(language.Effective(lang), key, nil)
	if renderErr != nil {
		slog.Warn("chat access refusal not converted: no reason renders", "session", session, "principal", principal, "cause", cause, "err", renderErr)
		unavailable, _ := c.Messages.ErrorText(language.Effective(lang), errReasonUnavailable)
		return cli.Phrase(unavailable, cause)
	}
	slog.Info("chat access refused", "session", session, "principal", principal, "err", cause)
	return &cli.AccessRefusedError{Reason: reason, Cause: cause}
}
