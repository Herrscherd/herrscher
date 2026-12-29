// Package forgecmd declares the commands over the pull requests and the issues of a forge: it reads their arguments,
// asks the desk, and renders what it answers.
package forgecmd

import (
	"context"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

// FamilyName is the word every project listing starts with.
const FamilyName = "forge"

const (
	groupPull  = "pr"
	groupIssue = "issue"
)

const (
	paramName  = "name"
	paramTitle = "title"
	paramBody  = "body"
	paramPath  = "path"
	paramLine  = "line"
	paramLimit = "limit"
	paramHead  = "head"
)

// Needs is what the commands ask of their host. Limit bounds one exchange with the forge, SpawnLimit the start of a
// reviewer. Language tells the language of a session and CallerLanguage the one of a caller that names no session.
// UnknownSession phrases the refusal of a session that does not exist, Listed tells whether the caller may see a
// session, Close closes one, and Clone finds the clone of a project, its refusals already phrased. Trust tells whose
// comments the review loop follows.
type Needs struct {
	Messages        *clitext.Messages
	Desk            *sessionforge.Desk
	Language        func(session string) i18n.Language
	CallerLanguage  func() i18n.Language
	UnknownSession  func(session string) error
	Listed          func(ctx context.Context, session string) bool
	Close           func(ctx context.Context, session string) error
	Clone           func(ctx context.Context, project, repository string) (string, error)
	Template        func(session string) worktreerules.Template
	ProjectTemplate func(project string) worktreerules.Template
	Trust           func() reviewloop.Trust
	Delegate        sessionforge.Delegate
	Limit           time.Duration
	SpawnLimit      time.Duration
}

type commands struct {
	Needs
}

type naming func(verb string) command.Name

type request struct {
	command.Input

	session  string
	language i18n.Language
}

type runner func(ctx context.Context, asked request) (contracts.Result, error)

// SessionCommands returns the commands that act on the pull request and the issues of a session.
func SessionCommands(needs Needs) ([]command.Command, error) {
	shared := commands{needs}
	var failures []error
	name := func(verb string) command.Name { return cli.TreeName(verb, &failures) }
	declared := []command.Command{
		command.Group(
			name(groupPull),
			shared.open(name),
			shared.status(name),
			shared.show(name),
			shared.checks(name),
			shared.threads(name),
			shared.reviewers(name),
			shared.commits(name),
			shared.reply(name),
			shared.ready(name),
			shared.resolve(name),
			shared.commentLine(name),
			shared.approve(name),
			shared.review(name),
			shared.verdict(name),
			shared.requestChanges(name),
			shared.merge(name),
			shared.inbox(name),
			shared.file(name),
		),
		command.Group(
			name(groupIssue),
			shared.issues(name),
			shared.issue(name),
			shared.openIssue(name),
			shared.commentIssue(name),
		),
		shared.end(name),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return declared, nil
}

// Family returns the commands that list the issues and the pull requests of a project.
func Family(needs Needs) (command.FamilyNode, error) {
	shared := commands{needs}
	var failures []error
	name := func(verb string) command.Name { return cli.TreeName(verb, &failures) }
	node := command.Family(name(FamilyName), contracts.RoleViewer, shared.projectIssues(name), shared.projectPulls(name))
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (c commands) onSession(name command.Name, effect contracts.Effect, run runner) command.LeafNode {
	return command.Leaf(name, effect, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		session := input.Get(paramName)
		asked := request{Input: input, session: session, language: c.Language(session)}
		result, err := run(ctx, asked)
		if err != nil {
			return contracts.Result{}, c.explain(asked.language, err)
		}
		return result, nil
	}).Bound(c.Limit).SessionParam(paramName)
}

func (c commands) onPull(name command.Name, effect contracts.Effect, run runner) command.LeafNode {
	return c.onSession(name, effect, run).Param(paramName, clitext.CmdParamSessionName, true)
}

func (c commands) readPull(name command.Name, run runner) command.LeafNode {
	return c.onPull(name, contracts.EffectRead, run).Role(contracts.RoleViewer)
}

func (c commands) writePull(name command.Name, run runner) command.LeafNode {
	return c.onPull(name, contracts.EffectSend, run).Sessions(command.SessionAll).Access(authz.SessionResource)
}

func (c commands) decidePull(name command.Name, effect contracts.Effect, run runner) command.LeafNode {
	return c.onPull(name, effect, run).
		Role(contracts.RoleOperator).
		Stewards(command.SessionAsks).
		Reach(contracts.UIReachAll()).
		Access(authz.SessionResource)
}

func (c commands) say(language i18n.Language, key clitext.Key, params clitext.Params) (string, error) {
	return say(c.Messages, language, key, params)
}

func say(messages *clitext.Messages, language i18n.Language, key clitext.Key, params clitext.Params) (string, error) {
	return messages.Text(language, key, clitext.Printable(params))
}

func (c commands) numbered(language i18n.Language, key clitext.Key, number int) (string, error) {
	return c.say(language, key, clitext.Params{clitext.ParamNumber: number})
}
