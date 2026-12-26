package handovercmd

import (
	"errors"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/handover"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
)

func (n Needs) explain(err error) error {
	if unwritten, found := errors.AsType[*handover.BriefError](err); found {
		return n.Messages.CausedFailure(i18n.English, unwritten.Cause, clitext.HandoffBriefFrom, clitext.Params{clitext.ParamSource: unwritten.Source})
	}
	if undelivered, found := errors.AsType[*handover.UndeliveredError](err); found {
		return n.Messages.CausedFailure(i18n.English, undelivered.Cause, clitext.HandoffNotDelivered, clitext.Params{clitext.ParamName: undelivered.Target})
	}
	if refused, found := errors.AsType[*handover.InheritedAccountError](err); found {
		return n.Messages.CausedFailure(i18n.English, refused.Cause, clitext.HandoffAccountInherited, clitext.Params{
			clitext.ParamVaultAccount: refused.Account,
			clitext.ParamSource:       refused.Order.Source,
			clitext.ParamCommand:      retryWithoutAccount(refused.Order),
		})
	}
	return err
}

func retryWithoutAccount(order handover.Order) string {
	words := []string{"herrscher", "session", verb}
	for _, flag := range []struct{ name, value string }{
		{paramName, order.Source},
		{paramTo, order.Target},
		{paramProject, order.Project},
		{paramModel, order.Model},
		{paramVendor, order.Vendor},
		{paramHost, order.Host},
		{paramUnder, order.Under},
		{paramChannel, order.Channel},
	} {
		if flag.value == "" {
			continue
		}
		for _, token := range cli.FlagArg(flag.name, flag.value) {
			words = append(words, shellquote.Word(token))
		}
	}
	return strings.Join(append(words, "--"+paramAccount, `""`), " ")
}
