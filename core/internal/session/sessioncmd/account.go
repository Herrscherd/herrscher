package sessioncmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
)

const (
	verbAccounts   = "accounts"
	verbSetAccount = "set-account"

	paramProfile = "profile"
	paramFresh   = "fresh"
	freshMarker  = "fresh"
)

// AccountNeeds is what the commands of the account of a session ask of their host.
type AccountNeeds struct {
	Messages *clitext.Messages
	Language func() i18n.Language
	Accounts *account.Desk
}

// Accounts returns the command that lists the accounts of a session, under the name that name gives it.
func Accounts(name func(verb string) command.Name, needs AccountNeeds) command.LeafNode {
	return command.Leaf(name(verbAccounts), contracts.EffectRead, func(_ context.Context, input command.Input) (contracts.Result, error) {
		listing, err := needs.Accounts.List(input.Get(paramName))
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(listingText(needs.Messages.For(needs.Language()), listing)), nil
	}).Role(contracts.RoleOperator).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

// SetAccount returns the command that changes the account of a session, under the name that name gives it.
func SetAccount(name func(verb string) command.Name, needs AccountNeeds) command.LeafNode {
	return command.Leaf(name(verbSetAccount), contracts.EffectAdmin, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		change := account.Change{Session: input.Get(paramName), Account: strings.TrimSpace(input.Get(paramProfile)), Fresh: input.Get(paramFresh) == freshMarker}
		if err := needs.Accounts.Set(ctx, change); err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(changeText(needs.Messages.For(needs.Language()), change)), nil
	}).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramProfile, clitext.CmdParamSessionSetAccountProfile, false).
		Param(paramFresh, clitext.CmdParamSessionSetAccountFresh, false)
}

func changeText(text *clitext.Translator, change account.Change) string {
	var key clitext.Key = clitext.SessionAccountNotice
	if change.Fresh {
		key = clitext.SessionAccountNoticeFresh
	}
	return text.Text(key, clitext.Params{clitext.ParamName: change.Session, clitext.ParamAccount: accountlist.Label(text, change.Account)})
}

func listingText(text *clitext.Translator, listing account.Listing) string {
	if listing.Host != "" {
		return text.Text(clitext.SessionAccountsOfHost, clitext.Params{clitext.ParamHost: listing.Host, clitext.ParamAccount: accountlist.Label(text, listing.Account)})
	}
	lines := []string{listing.Vendor + ": " + text.Text(clitext.AccountNativeLabel, nil)}
	for _, profile := range listing.Profiles {
		lines = append(lines, profileLine(text, profile, listing.Account))
	}
	return strings.Join(lines, "\n")
}

func profileLine(text *clitext.Translator, profile account.Profile, chosen string) string {
	line := profile.Name
	if profile.Default {
		line += " " + text.Text(clitext.DefaultMarker, nil)
	}
	if chosen == profile.Name {
		line += " " + text.Text(clitext.SessionAccountThis, nil)
	}
	return line
}
