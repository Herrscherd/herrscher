package hostview

import (
	"context"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
)

// AgentOn tells what host holds of the agent of session, and reports false when its accounts cannot be read.
func (h Moves) AgentOn(ctx context.Context, session relocation.Session, host string) (relocation.Agent, bool) {
	ctx, cancel := context.WithTimeout(ctx, fleet.AccountsLimit)
	defer cancel()
	listed, answered := h.accountsOn(ctx, host)
	if !answered {
		return relocation.Agent{}, false
	}
	return agentReading(session, listed), true
}

func (h Moves) accountsOn(ctx context.Context, host string) (accountlist.List, bool) {
	if host == "" {
		store, err := h.Placer.Profiles.Open()
		if err != nil {
			return nil, false
		}
		listed, err := store.Survey(ctx, accounts.OSRunner)
		return listed, err == nil
	}
	read, err := h.Accounts.AccountsOf(ctx, host)
	if err != nil || read.Fault != nil {
		return nil, false
	}
	return read.Accounts, true
}

func agentReading(session relocation.Session, listed accountlist.List) relocation.Agent {
	agent := relocation.Agent{Name: session.Backend, Account: session.Account}
	if slices.ContainsFunc(listed, func(row accountlist.Account) bool {
		return row.Vendor == session.Backend && row.State != accountlist.Unknown
	}) {
		agent.Installed = new(true)
	}
	row, found := chosenRow(listed, session.Backend, session.Account)
	if found {
		agent.Account = listed[row].Name
	}
	switch {
	case !found:
		agent.AccountAvailable = new(false)
	case listed[row].State == accountlist.Connected:
		agent.AccountAvailable = new(true)
	case listed[row].State == accountlist.Disconnected:
		agent.AccountAvailable = new(false)
	}
	return agent
}

func chosenRow(listed accountlist.List, vendor, account string) (int, bool) {
	if account == "" {
		if row, found := indexRow(listed, vendor, func(row accountlist.Account) bool { return row.Default }); found {
			return row, true
		}
		account = contracts.NativeProfile
	}
	return indexRow(listed, vendor, func(row accountlist.Account) bool { return row.Name == account })
}

func indexRow(listed accountlist.List, vendor string, match func(accountlist.Account) bool) (int, bool) {
	index := slices.IndexFunc(listed, func(row accountlist.Account) bool { return row.Vendor == vendor && match(row) })
	return index, index >= 0
}
