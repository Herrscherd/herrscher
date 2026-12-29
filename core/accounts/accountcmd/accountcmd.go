// Package accountcmd declares the commands that list the vendor accounts of the host, set their default and display name, and remove them.
package accountcmd

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
)

const argCount = 2

var errUsage = errors.New("account usage")

// Needs is everything the account commands work with.
type Needs struct {
	Messages *clitext.Messages
	Lang     func() i18n.Language
	Store    func() (accounts.Store, error)
	Run      accounts.Runner
	Users    func(vendor string, name contracts.ProfileName, isDefault bool) ([]string, error)
	Resuming func(vendor string) ([]string, error)
	Facts    func() map[accountlist.Key]accountlist.Facts
}

// Target reads the vendor and the profile name a command names.
func Target(messages *clitext.Messages, lang i18n.Language, args []string) (string, contracts.ProfileName, error) {
	if len(args) != argCount {
		return "", "", messages.Failure(lang, errUsage, clitext.AccountUsage, nil)
	}
	if _, err := declaration.HomeEnv(args[0]); err != nil {
		return "", "", err
	}
	name, err := contracts.ParseProfileName(args[1])
	if err != nil {
		return "", "", err
	}
	return args[0], name, nil
}

// List returns the accounts of the host with their state.
func (n Needs) List(ctx context.Context) (contracts.Result, error) {
	store, err := n.Store()
	if err != nil {
		return contracts.Result{}, err
	}
	listed, err := store.Survey(ctx, n.Run)
	if err != nil {
		return contracts.Result{}, err
	}
	if n.Facts != nil {
		listed.Attach(n.Facts())
	}
	return contracts.DataResult(listed), nil
}

// Default makes a stored profile the default of its vendor and returns what it says, with the sessions that resume on the vendor.
func (n Needs) Default(ctx context.Context, vendor string, name contracts.ProfileName) (string, error) {
	store, err := n.Store()
	if err != nil {
		return "", err
	}
	err = store.SetDefault(ctx, vendor, name)
	if err != nil {
		return "", err
	}
	resuming, err := n.Resuming(vendor)
	if err != nil {
		return "", err
	}
	lines := []string{n.text(clitext.AccountDefault, profileParams(vendor, name))}
	if len(resuming) > 0 {
		lines = append(lines, n.text(clitext.AccountResuming, clitext.Params{
			clitext.ParamCount:    len(resuming),
			clitext.ParamVendor:   vendor,
			clitext.ParamSessions: strings.Join(resuming, ", "),
		}))
	}
	return strings.Join(lines, "\n"), nil
}

// Label names a stored profile for display, or clears the name when text is empty.
func (n Needs) Label(ctx context.Context, vendor string, name contracts.ProfileName, text string) (string, error) {
	clean, err := accounts.ParseLabel(text)
	if err != nil {
		return "", n.Messages.Failure(n.Lang(), err, clitext.AccountLabelInvalid, clitext.Params{clitext.ParamMax: accountlist.MaxLabelLength})
	}
	store, err := n.Store()
	if err != nil {
		return "", err
	}
	if err := store.SetLabel(ctx, vendor, name, clean); err != nil {
		return "", err
	}
	if clean == "" {
		return n.text(clitext.AccountUnlabeled, profileParams(vendor, name)), nil
	}
	return n.text(clitext.AccountLabeled, labeledParams(vendor, name, clean)), nil
}

// Refuse returns the refusal when a live session uses the profile, and nil when it can be removed.
func (n Needs) Refuse(vendor string, name contracts.ProfileName) error {
	store, err := n.Store()
	if err != nil {
		return err
	}
	defaultName, err := store.Default(vendor)
	if err != nil {
		return err
	}
	users, err := n.Users(vendor, name, defaultName == string(name))
	if err != nil {
		return err
	}
	if len(users) == 0 {
		return nil
	}
	return n.Messages.Failure(n.Lang(), accounts.ErrInUse, clitext.AccountInUse, clitext.Params{
		clitext.ParamVendor:   vendor,
		clitext.ParamName:     string(name),
		clitext.ParamSessions: strings.Join(users, ", "),
	})
}

// Remove deletes a profile that no live session uses and returns what it says.
func (n Needs) Remove(ctx context.Context, vendor string, name contracts.ProfileName) (string, error) {
	if err := n.Refuse(vendor, name); err != nil {
		return "", err
	}
	store, err := n.Store()
	if err != nil {
		return "", err
	}
	if err := store.Remove(ctx, vendor, name, false); err != nil {
		return "", err
	}
	return n.text(clitext.AccountRemoved, profileParams(vendor, name)), nil
}

// ListRun is the run of the command that lists the accounts.
func (n Needs) ListRun(ctx context.Context, _ command.Input) (contracts.Result, error) {
	return n.List(ctx)
}

// DefaultRun is the run of the command that sets the default account.
func (n Needs) DefaultRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	vendor, name, err := Target(n.Messages, n.Lang(), input.Rest)
	if err != nil {
		return contracts.Result{}, err
	}
	text, err := n.Default(ctx, vendor, name)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(text), nil
}

// LabelRest names an account from the words of a command: the vendor, the profile, then the text of the name.
func (n Needs) LabelRest(ctx context.Context, args []string) (string, error) {
	if len(args) < argCount {
		return "", n.Messages.Failure(n.Lang(), errUsage, clitext.AccountUsage, nil)
	}
	vendor, name, err := Target(n.Messages, n.Lang(), args[:argCount])
	if err != nil {
		return "", err
	}
	return n.Label(ctx, vendor, name, strings.Join(args[argCount:], " "))
}

// LabelRun is the run of the command that names an account.
func (n Needs) LabelRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	text, err := n.LabelRest(ctx, input.Rest)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(text), nil
}

// RemoveRun is the run of the command that removes an account.
func (n Needs) RemoveRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	vendor, name, err := Target(n.Messages, n.Lang(), input.Rest)
	if err != nil {
		return contracts.Result{}, err
	}
	text, err := n.Remove(ctx, vendor, name)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(text), nil
}

func profileParams(vendor string, name contracts.ProfileName) clitext.Params {
	return clitext.Params{clitext.ParamVendor: vendor, clitext.ParamName: string(name)}
}

func labeledParams(vendor string, name contracts.ProfileName, label string) clitext.Params {
	params := profileParams(vendor, name)
	params[clitext.ParamLabel] = label
	return params
}

func (n Needs) text(key clitext.Key, params clitext.Params) string {
	return n.Messages.Line(n.Lang(), key, params)
}
