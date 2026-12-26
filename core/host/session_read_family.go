package host

import (
	"context"
	"encoding/json"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type sessionReadSource struct {
	store    *state.State
	partDir  string
	sessions *sessionTable
	models   *modelcatalog.Discovery
	folds    *transcripts.Cache
	branches worktree.BranchReader
	overview overviewSource
	messages *clitext.Messages
	lang     languageSource
}

func sessionReadCommands(src sessionReadSource) ([]contracts.Command, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	commands := []contracts.Command{
		sessionInfoLeaf(name("info"), src),
		sessionOverviewLeaf(name("overview"), src),
		sessionScrollbackLeaf(name("scrollback"), src),
		sessionContextLeaf(name("context"), src),
		sessionAccountsLeaf(name("accounts"), src),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return commands, nil
}

func recordedSessionReads(needs sessioncmd.ReadNeeds) ([]contracts.Command, error) {
	var failures []error
	commands := sessioncmd.Reads(sessionLeafNames(&failures), needs)
	return commands, errors.Join(failures...)
}

func sessionInfoLeaf(name contracts.Name, src sessionReadSource) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		budgeted, cancel := context.WithTimeout(ctx, worktree.SessionsBranchBudget)
		defer cancel()
		b, err := json.Marshal(sessionInfos(budgeted, src.store, src.partDir, src.folds, src.branches, src.sessions.compaction, knownTermsOfSessions(src.models)))
		return contracts.DataResult(string(b)), err
	}).Core(true).Role(contracts.RoleViewer).Sessions(contracts.SessionAll)
}

func sessionOverviewLeaf(name contracts.Name, src sessionReadSource) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		budgeted, cancel := context.WithTimeout(ctx, worktree.SessionsBranchBudget)
		defer cancel()
		b, err := json.Marshal(src.overview.overviews(budgeted))
		return contracts.DataResult(string(b)), err
	}).Role(contracts.RoleOperator).Reach(contracts.UIReachAll())
}

func sessionScrollbackLeaf(name contracts.Name, src sessionReadSource) contracts.LeafNode {
	log := src.store.Log()
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		b, err := json.Marshal(cliScrollback(log, src.partDir, in.Get(paramName), clitext.CallerLanguage(ctx, src.lang)))
		return contracts.DataResult(string(b)), err
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

func sessionContextLeaf(name contracts.Name, src sessionReadSource) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		return cli.Data(sizeSessionContext(ctx, src.store, src.sessions, in.Get(paramName)))
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

func sessionAccountsLeaf(name contracts.Name, src sessionReadSource) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(listSessionAccounts(src.sessions.messages, src.lang(), src.store, input.Get(paramName)))
	}).Role(contracts.RoleOperator).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}
