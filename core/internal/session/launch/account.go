package launch

import (
	"cmp"
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// AccountCheckTimeout bounds the account check a session start runs on a remote host.
const AccountCheckTimeout = 30 * time.Second

// PlanAccount returns the account a session on host spends on, asked by its caller or set by its agent, once it is known to work there. An empty answer is the login of the machine.
func (c *Chooser) PlanAccount(ctx context.Context, runtime Runtime, host, asked string) (string, error) {
	account := cmp.Or(asked, c.profile(runtime.Agent).Account)
	err := c.checkAccount(ctx, runtime, host, account)
	if err == nil {
		return account, nil
	}
	if account != asked {
		return "", &refusalError{cause: err, key: clitext.HostErrAccountOfAgent, params: clitext.Params{clitext.ParamAgent: runtime.Agent}}
	}
	return "", err
}

// CheckConnection refuses a connection the session cannot use: next to an account, on an unknown provider, or not valid for the provider.
func (c *Chooser) CheckConnection(ctx context.Context, runtime Runtime, account, connection string) error {
	if connection == "" {
		return nil
	}
	if account != "" {
		return &refusalError{kind: ErrAccountConnection, key: clitext.HostErrAccountConnection, params: clitext.Params{clitext.ParamConnection: connection, clitext.ParamAccount: account}}
	}
	vendor, err := c.Vendor(ctx, runtime)
	if err != nil || vendor == "" {
		return &refusalError{kind: ErrAccountVendor, cause: err, key: clitext.HostErrConnectionVendor, params: clitext.Params{clitext.ParamConnection: connection}}
	}
	return c.needs.Accounts.CheckConnection(ctx, vendor, connection)
}

func (c *Chooser) checkAccount(ctx context.Context, runtime Runtime, host, account string) error {
	if account == "" {
		return nil
	}
	vendor, err := c.Vendor(ctx, runtime)
	if err != nil || vendor == "" {
		return &refusalError{kind: ErrAccountVendor, cause: err, key: clitext.HostErrAccountResolve, params: clitext.Params{clitext.ParamAccount: account}}
	}
	if host == "" {
		return c.needs.Accounts.Check(ctx, host, vendor, account)
	}
	ctx, cancel := context.WithTimeout(ctx, AccountCheckTimeout)
	defer cancel()
	if err := c.needs.Accounts.Check(ctx, host, vendor, account); err != nil {
		return &refusalError{cause: err, key: clitext.HostErrAccountOnHost, params: clitext.Params{clitext.ParamAccount: account, clitext.ParamHost: host}}
	}
	return nil
}
