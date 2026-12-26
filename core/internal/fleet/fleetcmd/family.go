// Package fleetcmd is the commands about the hosts that run sessions.
package fleetcmd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

// FamilyName is the family of the host commands.
const FamilyName = "host"

const (
	hostResource = contracts.Resource(FamilyName)
	keyScanLimit = contracts.DefaultBound

	verbAccounts  = "accounts"
	verbCheck     = "check"
	verbForget    = "rm"
	verbProvision = "provision"
	verbSet       = "set"
	verbStart     = "start"
	verbTrust     = "trust"

	paramName         = "name"
	paramSSH          = "ssh"
	paramWorkspace    = "workspace"
	paramHostKey      = "host-key"
	paramAllowProject = "allow-project"
	paramAllowAll     = "allow-all-projects"
	paramMaxSessions  = "max-sessions"
	paramWhenFull     = "when-full"
	paramEphemeral    = "ephemeral"
	paramHourlyPrice  = "hourly-price"
	paramCurrency     = "currency"
	paramStartAt      = "start-at"
	paramStartCommand = "start-command"
	paramTailnetPort  = "tailnet-port"
)

// Needs is what the host commands work with. ProvisionLimit bounds the build of the binary and its transfer to a host.
type Needs struct {
	Messages       *clitext.Messages
	Lang           func() i18n.Language
	Desk           *fleet.Desk
	ProvisionLimit time.Duration
	TailnetPort    func() (int, error)
	NearImages     func() bool
}

type commands struct {
	Needs
}

// Family returns the commands that register, check and change hosts.
func Family(needs Needs) (contracts.FamilyNode, error) {
	return commands{Needs: needs}.node()
}

func (c commands) node() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(FamilyName), contracts.RoleOperator,
		contracts.Leaf(name("add"), contracts.EffectAdmin, c.addRun).HumanDecides(confirmsAdd).Bound(c.addLimit()).Access(hostResource).
			ValueParam(paramName, clitext.CmdParamHostAddName, false).
			Param(paramSSH, clitext.CmdParamHostAddSSH, true).
			Param(paramWorkspace, clitext.CmdParamHostAddWorkspace, true).
			ValueParam(paramHostKey, clitext.CmdParamHostAddHostKey, false).
			ValueParam(paramAllowProject, clitext.CmdParamHostAddProjects, false).
			Param(paramAllowAll, clitext.CmdParamHostAddAllowAll, false).
			ValueParam(paramMaxSessions, clitext.CmdParamHostAddMax, false).
			ValueParam(paramWhenFull, clitext.CmdParamHostAddWhenFull, false).
			ValueParam(paramEphemeral, clitext.CmdParamHostAddEphemeral, false).
			ValueParam(paramHourlyPrice, clitext.CmdParamHostAddHourlyPrice, false).
			ValueParam(paramCurrency, clitext.CmdParamHostAddCurrency, false).
			ValueParam(paramStartAt, clitext.CmdParamHostAddStartAt, false).
			ValueParam(paramStartCommand, clitext.CmdParamHostAddStartCommand, false).CommandLine(),
		contracts.Leaf(name("list"), contracts.EffectRead, c.listRun).Role(contracts.RoleViewer).Sessions(contracts.SessionAll),
		contracts.Leaf(name(verbAccounts), contracts.EffectRead, c.accountsRun).Bound(fleet.AccountsLimit).
			ValueParam(paramName, clitext.CmdParamHostAccountsName, false),
		contracts.Leaf(name(verbCheck), contracts.EffectRead, c.checkRun).Bound(fleet.CheckLimit).
			ValueParam(paramName, clitext.CmdParamHostCheckName, false),
		contracts.Leaf(name(verbProvision), contracts.EffectAdmin, c.provisionRun).Bound(c.ProvisionLimit).Access(hostResource).
			ValueParam(paramName, clitext.CmdParamHostCheckName, false),
		contracts.Leaf(name(verbTrust), contracts.EffectAdmin, c.trustRun).HumanDecides(cli.AlwaysHuman).Access(hostResource).
			ValueParam(paramName, clitext.CmdParamHostSetName, false).
			ValueParam(paramHostKey, clitext.CmdParamHostTrustKey, false),
		contracts.Leaf(name(verbSet), contracts.EffectAdmin, c.setRun).HumanDecides(decidesSet).Access(hostResource).
			ValueParam(paramName, clitext.CmdParamHostSetName, false).
			ValueParam(paramAllowProject, clitext.CmdParamHostSetProjects, false).
			Param(paramAllowAll, clitext.CmdParamHostSetAllowAll, false).
			ValueParam(paramMaxSessions, clitext.CmdParamHostAddMax, false).
			ValueParam(paramWhenFull, clitext.CmdParamHostSetWhenFull, false).
			ValueParam(paramEphemeral, clitext.CmdParamHostSetEphemeral, false).
			ValueParam(paramHourlyPrice, clitext.CmdParamHostSetHourlyPrice, false).
			ValueParam(paramCurrency, clitext.CmdParamHostSetCurrency, false).
			ValueParam(paramStartAt, clitext.CmdParamHostSetStartAt, false).
			ValueParam(paramStartCommand, clitext.CmdParamHostSetStartCommand, false).CommandLine(),
		contracts.Leaf(name(verbStart), contracts.EffectAdmin, c.startRun).HumanDecides(cli.AlwaysHuman).Bound(fleet.StartLimit).Access(hostResource).
			ValueParam(paramName, clitext.CmdParamHostStartName, false),
		contracts.Leaf(name(verbForget), contracts.EffectAdmin, c.forgetRun).Access(hostResource).
			ValueParam(paramName, clitext.CmdParamHostCheckName, false),
		contracts.Leaf(name("discover"), contracts.EffectRead, c.discoverRun).
			ValueParam(paramTailnetPort, clitext.CmdParamDiscoverTailnetPort, false),
	).Daemon(contracts.DaemonIfRunning)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func confirmsKey(args []string) bool {
	return cli.HasFlag(args, "--"+paramHostKey)
}

func allowsProjects(args []string) bool {
	return cli.HasPrefixWord(args, "--allow-")
}

func confirmsAdd(args []string) bool {
	return confirmsKey(args) || runsStartCommand(args)
}

func decidesSet(args []string) bool {
	return allowsProjects(args) || runsStartCommand(args)
}

func runsStartCommand(args []string) bool {
	return cli.HasFlag(args, "--"+paramStartCommand)
}

func nameOf(input contracts.Input) string {
	return cli.FirstOperand(input.Get(paramName), input.Rest)
}

func (c commands) target(input contracts.Input, verb string) (string, error) {
	if name := nameOf(input); name != "" {
		return name, nil
	}
	hosts := c.Desk.Hosts()
	if len(hosts) == 1 {
		return hosts[0].Name, nil
	}
	return "", fleet.NameRequired(hosts, verb)
}

func (c commands) listRun(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	hosts := c.Desk.Hosts()
	running := make([]int, len(hosts))
	for index := range hosts {
		running[index] = c.Desk.Running(hosts[index].Name)
	}
	listing := hostListing{
		hosts:         hosts,
		running:       running,
		local:         fleet.ReadLocal(ctx),
		localSessions: c.Desk.Running(""),
		nearImages:    c.NearImages(),
	}
	return contracts.DataResult(listing), nil
}

func (c commands) checkRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := c.target(input, verbCheck)
	if err != nil {
		return contracts.Result{}, err
	}
	report, err := c.Desk.Check(ctx, name)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(viewOf(c.Messages, c.Lang(), &report)), nil
}

func (c commands) provisionRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, c.ProvisionLimit)
	defer cancel()
	text, err := c.provision(ctx, input)
	if errors.Is(err, context.DeadlineExceeded) {
		err = c.Messages.CausedFailure(i18n.English, err, clitext.ProvisionDeadline, clitext.Params{clitext.ParamLimit: c.ProvisionLimit.String()})
	}
	return cli.Data(text, err)
}

func (c commands) provision(ctx context.Context, input contracts.Input) (string, error) {
	name, err := c.target(input, verbProvision)
	if err != nil {
		return "", err
	}
	host, err := c.Desk.Provision(ctx, name)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("provisioned %s with herrscher %s (%s/%s)", host.Name, host.Version, host.GOOS, host.GOARCH), nil
}

func (c commands) trustRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(c.trust(ctx, input))
}

func (c commands) trust(ctx context.Context, input contracts.Input) (string, error) {
	name, err := c.target(input, verbTrust)
	if err != nil {
		return "", err
	}
	presented, err := c.Desk.Trust(ctx, name, strings.TrimSpace(input.Get(paramHostKey)))
	if err != nil {
		return "", err
	}
	if !presented.Pinned {
		return presentedKey(c.Messages, c.Lang(), name, presented.Key), nil
	}
	return c.Messages.Text(c.Lang(), clitext.HostKeyTrusted, clitext.Params{clitext.ParamHost: name, clitext.ParamFingerprint: presented.Key.Fingerprint})
}

func (c commands) setRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(c.set(input))
}

func (c commands) set(input contracts.Input) (string, error) {
	name, err := c.target(input, verbSet)
	if err != nil {
		return "", err
	}
	change, err := changeOf(input)
	if err != nil {
		return "", err
	}
	if err := c.Desk.Set(name, change); err != nil {
		return "", refusedInput(err, input)
	}
	return c.Messages.Text(c.Lang(), clitext.HostSetDone, clitext.Params{clitext.ParamHost: name})
}

func (c commands) startRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(c.start(ctx, input))
}

func (c commands) start(ctx context.Context, input contracts.Input) (string, error) {
	name, err := c.target(input, verbStart)
	if err != nil {
		return "", err
	}
	if err := c.Desk.Start(ctx, name); err != nil {
		return "", startRefusal(c.Messages, err)
	}
	return c.Messages.Text(c.Lang(), clitext.HostStarted, clitext.Params{clitext.ParamHost: name})
}

func (c commands) forgetRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := c.target(input, verbForget)
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data("forgot "+name, c.Desk.Forget(name))
}
