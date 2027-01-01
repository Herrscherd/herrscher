package issuetrigger

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

func (p *Poller) task(issue forge.Issue) string {
	return p.messages.For(p.language()).Text(clitext.ServeIssueTask, map[string]any{
		clitext.ParamNumber: issue.Ref.Number(),
		clitext.ParamTitle:  clitext.WithoutTags(termpaint.Escape(issue.Title).String()),
		clitext.ParamURL:    clitext.WithoutTags(termpaint.Escape(issue.URL).String()),
		clitext.ParamBody:   clitext.WithoutTags(termpaint.EscapeLines(issue.Body).String()),
	})
}

func undeliveredNotice(repo string, number, failures int) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeIssueTaskUndelivered, Args: []contracts.Arg{
		contracts.Text("Issue", fmt.Sprintf("%s#%d", repo, number)),
		contracts.Count(failures),
	}}
}
