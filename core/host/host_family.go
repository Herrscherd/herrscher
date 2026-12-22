package host

import (
	"context"
	"errors"
	"io"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	nsHost       = "host"
	hostResource = contracts.Resource(nsHost)

	hostKeyScanBudget = contracts.DefaultBound
	hostAddLimit      = hostKeyScanBudget + provisionLimit
)

func allowFlagArgument(args []string) bool {
	return approval.HasPrefixWord(args, "--allow-")
}

func hostKeyArgument(args []string) bool {
	return approval.HasFlag(args, "--host-key")
}

type hostFamily struct {
	messages    *hostMessages
	cliMessages *clitext.Messages
	lang        languageSource
	warn        io.Writer
	store       *state.State
	layout      RuntimeLayout
}

func mountHostFamily(reg *cli.Registry, family hostFamily) error {
	node, err := family.node()
	if err != nil {
		return err
	}
	return mountNative(reg, node)
}

func (f hostFamily) node() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsHost), contracts.RoleOperator,
		contracts.Leaf(name("add"), contracts.EffectAdmin, f.addRun).HumanDecides(hostKeyArgument).Bound(hostAddLimit).Access(hostResource).
			ValueParam(paramName, clitext.CmdParamHostAddName, false).
			Param("ssh", clitext.CmdParamHostAddSSH, true).
			Param("workspace", clitext.CmdParamHostAddWorkspace, true).
			ValueParam(paramHostKey, clitext.CmdParamHostAddHostKey, false).
			ValueParam(paramAllowProject, clitext.CmdParamHostAddProjects, false).
			Param(paramAllowAll, clitext.CmdParamHostAddAllowAll, false).
			ValueParam(paramMaxSessions, clitext.CmdParamHostAddMax, false).
			ValueParam(paramWhenFull, clitext.CmdParamHostAddWhenFull, false).
			ValueParam(paramEphemeral, clitext.CmdParamHostAddEphemeral, false).
			ValueParam(paramHourlyPrice, clitext.CmdParamHostAddHourlyPrice, false).
			ValueParam(paramCurrency, clitext.CmdParamHostAddCurrency, false).
			ValueParam(paramStartAt, clitext.CmdParamHostAddStartAt, false),
		contracts.Leaf(name("list"), contracts.EffectRead, f.listRun).Role(contracts.RoleViewer).Sessions(contracts.SessionAll),
		contracts.Leaf(name("check"), contracts.EffectRead, f.checkRun(checkPlan{open: runnerFor, rounds: defaultCheckRounds()})).Bound(hostCheckLimit).
			ValueParam(paramName, clitext.CmdParamHostCheckName, false),
		contracts.Leaf(name("provision"), contracts.EffectAdmin, f.provisionRun(provisionLimit, runnerFor)).Bound(provisionLimit).Access(hostResource).
			ValueParam(paramName, clitext.CmdParamHostCheckName, false),
		contracts.Leaf(name("trust"), contracts.EffectAdmin, f.trustRun).HumanDecides(alwaysHuman).Access(hostResource).
			ValueParam(paramName, clitext.CmdParamHostSetName, false).
			ValueParam(paramHostKey, clitext.CmdParamHostTrustKey, false),
		contracts.Leaf(name("set"), contracts.EffectAdmin, f.setRun).HumanDecides(allowFlagArgument).Access(hostResource).
			ValueParam(paramName, clitext.CmdParamHostSetName, false).
			ValueParam(paramAllowProject, clitext.CmdParamHostSetProjects, false).
			Param(paramAllowAll, clitext.CmdParamHostSetAllowAll, false).
			ValueParam(paramMaxSessions, clitext.CmdParamHostAddMax, false).
			ValueParam(paramWhenFull, clitext.CmdParamHostSetWhenFull, false).
			ValueParam(paramEphemeral, clitext.CmdParamHostSetEphemeral, false).
			ValueParam(paramHourlyPrice, clitext.CmdParamHostSetHourlyPrice, false).
			ValueParam(paramCurrency, clitext.CmdParamHostSetCurrency, false).
			ValueParam(paramStartAt, clitext.CmdParamHostSetStartAt, false),
		contracts.Leaf(name("rm"), contracts.EffectAdmin, f.rmRun).Access(hostResource).
			ValueParam(paramName, clitext.CmdParamHostCheckName, false),
		contracts.Leaf(name("discover"), contracts.EffectRead, f.discoverRun).
			ValueParam(paramTailnetPort, clitext.CmdParamDiscoverTailnetPort, false),
	).Daemon(contracts.DaemonIfRunning)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (f hostFamily) addRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	outcome, err := addHost(ctx, f.messages, f.cliMessages, f.lang, f.warn, f.layout, f.store, input)
	if errors.Is(err, context.DeadlineExceeded) {
		err = wrapHost(f.messages, err, msgProvisionDeadline, map[string]any{limitParam: hostAddLimit.String()})
	}
	if err != nil {
		return contracts.Result{}, outcome.stopped(err, f.cliMessages, f.lang(), input.JSON)
	}
	if input.JSON {
		return cli.Data(outcome.json())
	}
	return cli.Data(outcome.render(f.cliMessages, f.lang()), nil)
}

func (f hostFamily) listRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(listHosts(f.cliMessages, f.lang(), f.store, input.JSON))
}

func (f hostFamily) checkRun(plan checkPlan) cli.Runner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(checkRegisteredHost(ctx, plan, f.messages, f.cliMessages, f.lang, f.warn, f.layout, f.store, input))
	}
}

func (f hostFamily) provisionRun(limit time.Duration, open runnerOpener) cli.Runner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		text, err := provisionRegisteredHost(ctx, open, f.messages, f.cliMessages, f.lang, f.warn, f.layout, f.store, input)
		if errors.Is(err, context.DeadlineExceeded) {
			err = wrapHost(f.messages, err, msgProvisionDeadline, map[string]any{limitParam: limit.String()})
		}
		return cli.Data(text, err)
	}
}

func (f hostFamily) trustRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(trustHost(ctx, f.messages, f.cliMessages, f.lang, f.store, input))
}

func (f hostFamily) setRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(setHost(f.cliMessages, f.lang, f.store, input))
}

func (f hostFamily) rmRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(forgetHost(f.store, input))
}

func (f hostFamily) discoverRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	port, err := tailnetProbePort(f.messages, input)
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(discoverHosts(ctx, f.cliMessages, f.lang, port, input.JSON))
}
