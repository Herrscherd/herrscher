package fleetcmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

type hostAccountsView struct {
	Host     string           `json:"host"`
	Accounts accountlist.List `json:"accounts"`
	Error    string           `json:"error,omitempty"`
}

type accountsView []hostAccountsView

func (c commands) accountsRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	name := nameOf(input)
	if name == "" {
		return contracts.DataResult(c.accountsViewOf(c.Desk.Accounts(ctx))), nil
	}
	read, err := c.Desk.AccountsOf(ctx, name)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.accountsViewOf([]fleet.HostAccounts{read})), nil
}

func (c commands) accountsViewOf(read []fleet.HostAccounts) accountsView {
	view := make(accountsView, 0, len(read))
	for _, host := range read {
		shown := hostAccountsView{Host: host.Host, Accounts: host.Accounts}
		if host.Fault != nil {
			shown.Error = findingText(c.Messages, c.Lang(), *host.Fault)
		}
		view = append(view, shown)
	}
	return view
}

func (v accountsView) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	text := messages.For(lang)
	if len(v) == 0 {
		return text.Text(clitext.HostAccountsNoHost, nil), text.Err()
	}
	var lines []string
	for _, host := range v {
		if host.Error != "" {
			lines = append(lines, host.Host+": "+host.Error)
			continue
		}
		lines = append(lines, host.Host)
		for _, line := range host.Accounts.Lines(text) {
			lines = append(lines, "  "+line)
		}
	}
	return strings.Join(lines, "\n"), text.Err()
}
