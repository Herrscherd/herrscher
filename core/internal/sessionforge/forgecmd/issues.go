package forgecmd

import (
	"context"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	verbIssueList    = "list"
	verbIssueShow    = "show"
	verbIssueOpen    = "open"
	verbIssueComment = "comment"

	paramNumber = "number"
	paramLabels = "labels"
	paramState  = "state"
)

type issueView struct {
	assignedView

	Number    int         `json:"number"`
	Title     string      `json:"title"`
	State     string      `json:"state"`
	URL       string      `json:"url"`
	Author    string      `json:"author"`
	Labels    []string    `json:"labels"`
	UpdatedAt string      `json:"updatedAt,omitempty"`
	Body      string      `json:"body,omitempty"`
	Tasks     *issueTasks `json:"tasks,omitempty"`
	Branch    string      `json:"branch"`
}

type issueTasks struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

type openedIssueView struct {
	issueView

	Linked bool `json:"linked"`
}

type issueListing struct {
	Issues     []issueView `json:"issues"`
	Truncated  bool        `json:"truncated"`
	SentInFull bool        `json:"sentInFull,omitempty"`
}

func (c commands) onIssues(name command.Name, effect contracts.Effect, run runner) command.LeafNode {
	return c.onSession(name, effect, run).
		Sessions(command.SessionAll).
		Param(paramName, clitext.CmdParamSessionIssueName, true)
}

func (c commands) issues(name naming) command.LeafNode {
	return c.onIssues(name(verbIssueList), contracts.EffectRead, c.listIssues).Core(true).Role(contracts.RoleViewer).
		ValueParam(paramState, clitext.CmdParamSessionIssueState, false).
		ValueParam(paramLabels, clitext.CmdParamSessionIssueLabels, false).
		ValueParam(paramLimit, clitext.CmdParamSessionIssueLimit, false)
}

func (c commands) issue(name naming) command.LeafNode {
	return c.onIssues(name(verbIssueShow), contracts.EffectRead, c.showIssue).Core(true).Role(contracts.RoleViewer).
		ValueParam(paramNumber, clitext.CmdParamSessionIssueNumber, true)
}

func (c commands) openIssue(name naming) command.LeafNode {
	return c.onIssues(name(verbIssueOpen), contracts.EffectSend, c.recordIssue).Access(authz.SessionResource).
		ValueParam(paramTitle, clitext.CmdParamSessionIssueTitle, true).
		ValueParam(paramBody, clitext.CmdParamSessionIssueBody, false).
		ValueParam(paramLabels, clitext.CmdParamSessionIssueLabels, false)
}

func (c commands) commentIssue(name naming) command.LeafNode {
	return c.onIssues(name(verbIssueComment), contracts.EffectSend, func(ctx context.Context, asked request) (contracts.Result, error) {
		number, err := c.Desk.CommentIssue(ctx, asked.session, asked.Get(paramNumber), asked.Get(paramBody))
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(c.numbered(asked.language, clitext.SessionIssueCommented, number))
	}).Access(authz.SessionResource).
		ValueParam(paramNumber, clitext.CmdParamSessionIssueNumber, true).
		ValueParam(paramBody, clitext.CmdParamSessionIssueBody, true)
}

func (c commands) projectTemplate(project string) worktreerules.Template {
	if c.ProjectTemplate == nil {
		return worktreerules.Template{}
	}
	return c.ProjectTemplate(project)
}

func (c commands) template(session string) worktreerules.Template {
	if c.Template == nil {
		return worktreerules.Template{}
	}
	return c.Template(session)
}

func (c commands) listIssues(ctx context.Context, asked request) (contracts.Result, error) {
	list, err := c.Desk.Issues(ctx, asked.session, sessionforge.IssueFilter{
		State:  asked.Get(paramState),
		Labels: asked.Get(paramLabels),
		Limit:  asked.Get(paramLimit),
	})
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Rendered(viewOfIssues(list, c.template(asked.session)), func(*clitext.Messages, i18n.Language) (string, error) {
		return c.issuesText(asked.language, list)
	}), nil
}

func (c commands) issuesText(language i18n.Language, list sessionforge.IssueList) (string, error) {
	if len(list.Items) == 0 && !list.Truncated {
		return c.say(language, clitext.SessionIssueNone, clitext.Params{clitext.ParamRepo: list.Repo.String()})
	}
	lines := make([]string, 0, len(list.Items)+1)
	for index := range list.Items {
		issue := list.Items[index]
		lines = append(lines, "#"+strconv.Itoa(issue.Ref.Number())+"\t"+sessionforge.IssueState(issue)+"\t"+termpaint.Escape(issue.Title).String()+"\t"+termpaint.Escape(issue.URL).String())
	}
	if list.Truncated {
		more, err := c.say(language, clitext.SessionIssueTruncated, clitext.Params{clitext.ParamCount: list.Limit})
		if err != nil {
			return "", err
		}
		lines = append(lines, more)
	}
	return strings.Join(lines, "\n"), nil
}

func (c commands) showIssue(ctx context.Context, asked request) (contracts.Result, error) {
	issue, err := c.Desk.Issue(ctx, asked.session, asked.Get(paramNumber))
	if err != nil {
		return contracts.Result{}, err
	}
	view := viewOfIssue(issue, "", c.template(asked.session))
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		return issueText(view), nil
	}), nil
}

func issueText(view issueView) string {
	text := "#" + strconv.Itoa(view.Number) + " " + termpaint.Escape(view.Title).String() + "\n" + view.State + "\t" + termpaint.Escape(view.URL).String()
	if len(view.Labels) > 0 {
		text += "\n" + termpaint.Escape(strings.Join(view.Labels, ", ")).String()
	}
	return text + "\n\n" + remoteBody(view.Body)
}

func (c commands) recordIssue(ctx context.Context, asked request) (contracts.Result, error) {
	opened, linked, err := c.Desk.OpenIssue(ctx, asked.session, sessionforge.NewIssue{
		Title:  asked.Get(paramTitle),
		Body:   asked.Get(paramBody),
		Labels: asked.Get(paramLabels),
	})
	if err != nil {
		return contracts.Result{}, err
	}
	var key clitext.Key = clitext.SessionIssueOpened
	if !linked {
		key = clitext.SessionIssueOpenedUnlinked
	}
	return cli.Rendered(openedIssueView{issueView: viewOfIssue(opened, "", c.template(asked.session)), Linked: linked}, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.say(asked.language, key, clitext.Params{clitext.ParamNumber: opened.Ref.Number(), clitext.ParamURL: opened.URL})
	}), nil
}

func viewOfIssues(list sessionforge.IssueList, template worktreerules.Template) issueListing {
	views := make([]issueView, 0, len(list.Items))
	for index := range list.Items {
		view := viewOfIssue(list.Items[index], list.Viewer, template)
		view.Body = ""
		views = append(views, view)
	}
	return issueListing{Issues: views, Truncated: list.Truncated, SentInFull: list.SentInFull}
}

func viewOfIssue(issue contractsforge.Issue, viewer string, template worktreerules.Template) issueView {
	view := issueView{
		Number:       issue.Ref.Number(),
		Title:        issue.Title,
		State:        sessionforge.IssueState(issue),
		URL:          issue.URL,
		Author:       issue.Author.Login,
		Labels:       listed(issue.Labels),
		Body:         issue.Body,
		Branch:       sessionforge.IssueBranch(issue, template),
		UpdatedAt:    stampOf(issue.UpdatedAt),
		assignedView: assignedOf(issue.Assignees, viewer),
	}
	if tally := forge.CountTasks(issue.Body); tally.Total > 0 {
		view.Tasks = &issueTasks{Done: tally.Checked, Total: tally.Total}
	}
	return view
}
