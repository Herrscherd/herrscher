// Package gitcmd declares the commands over the git checkout of a session: it reads their arguments, asks the domain, and
// renders what it answers.
package gitcmd

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/reviewview"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
)

const (
	baseSourceRecorded = "recorded"
	baseSourceInferred = "inferred"
)

const (
	paramName    = "name"
	paramSummary = "summary"
	paramQuery   = "query"
	paramLimit   = "limit"
	paramMessage = "message"
	paramAll     = "all"
	paramPath    = "path"
	paramHash    = "hash"
)

// Needs is what the commands ask of their host. Language is the one of the operator, for a caller that sends none.
// UnknownSession refuses the name of a session that is not there. Review tells what a session knows of its review before a
// pull request. CommitLimit bounds a commit and PushLimit a push.
type Needs struct {
	Messages       *clitext.Messages
	Language       func() i18n.Language
	Sessions       sessiongit.Sessions
	UnknownSession func(session string) error
	Review         func(ctx context.Context, session sessiongit.Session) reviewview.Local
	CommitLimit    time.Duration
	PushLimit      time.Duration
}

type commands struct {
	Needs
}

// SessionCommands returns the commands that read, commit, push and revert the git checkout of a session.
func SessionCommands(needs Needs) ([]command.Command, error) {
	shared := commands{needs}
	var failures []error
	leaf := func(verb string, effect contracts.Effect, run func(context.Context, command.Input) (contracts.Result, error)) command.LeafNode {
		return command.Leaf(cli.TreeName(verb, &failures), effect, run).
			Reach(contracts.UIReachAll()).Sessions(command.SessionAsks).Stewards(command.SessionAll).
			SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true)
	}
	declared := []command.Command{
		leaf("git", contracts.EffectRead, shared.status).Role(contracts.RoleOperator),
		leaf("commit", contracts.EffectWrite, shared.commit).Bound(needs.CommitLimit).
			Access(authz.SessionResource).Role(contracts.RoleOperator).
			ValueParam(paramMessage, clitext.CmdParamSessionCommitMessage, true).
			Param(paramAll, clitext.CmdParamSessionCommitAll, false),
		leaf("commits", contracts.EffectRead, shared.commits).Role(contracts.RoleMember),
		leaf("changes", contracts.EffectRead, shared.changes).Role(contracts.RoleMember).
			Param(paramSummary, clitext.CmdParamSessionChangesSummary, false),
		leaf("files", contracts.EffectRead, shared.files).Role(contracts.RoleMember).
			ValueParam(paramQuery, clitext.CmdParamSessionFilesQuery, false).
			ValueParam(paramLimit, clitext.CmdParamSessionFilesLimit, false),
		leaf("push", contracts.EffectSend, shared.push).Bound(needs.PushLimit).
			Access(authz.SessionResource).Role(contracts.RoleOperator),
		leaf("revert", contracts.EffectWrite, shared.revert).
			Access(authz.SessionResource).Role(contracts.RoleOperator).
			ValueParam(paramPath, clitext.CmdParamSessionRevertPath, true).
			ValueParam(paramHash, clitext.CmdParamSessionRevertHash, true),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return declared, nil
}

func nameParams(session string) clitext.Params {
	return clitext.Printable(clitext.Params{clitext.ParamName: session})
}

func marshaled(view any) (contracts.Result, error) {
	encoded, err := json.Marshal(view)
	return contracts.DataResult(string(encoded)), err
}

func (c commands) local(name string) (sessiongit.Session, error) {
	session, err := sessiongit.Find(c.Sessions, name)
	if err != nil {
		return sessiongit.Session{}, err
	}
	return session, session.Local()
}

func baseSource(session sessiongit.Session) string {
	if session.Base != "" {
		return baseSourceRecorded
	}
	return baseSourceInferred
}

func (c commands) language(ctx context.Context) i18n.Language {
	return clitext.CallerLanguage(ctx, c.Language)
}
