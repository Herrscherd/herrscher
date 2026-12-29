package connectorcmd

import (
	"context"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
)

// Parameter names of the add command, which the terminal reads by name.
const (
	ParamKind    = "kind"
	ParamFolders = "folders"
	ParamAgents  = "agents"
	ParamDefault = "default"
)

const secretEnvSuffix = "-env"

// SecretEnvParam names the terminal flag that carries the environment variable of a secret setting.
func SecretEnvParam(key string) string {
	return key + secretEnvSuffix
}

func declareAddParams(leaf command.LeafNode, conn *connector.Connector) command.LeafNode {
	leaf = leaf.ValueParam(paramName, clitext.CmdParamConnectorNew, false).
		ValueParam(ParamKind, clitext.CmdParamConnectorKind, false).
		ValueParam(ParamFolders, clitext.CmdParamConnectorFolders, false).
		ValueParam(ParamAgents, clitext.CmdParamConnectorAgents, false).
		Param(ParamDefault, clitext.CmdParamConnectionDefault, false)
	for _, setting := range connectors.PlainSettings(conn) {
		leaf = leaf.ValueParam(setting.Key, setting.Help, false)
	}
	return leaf
}

func (c *Commands) addLeaf(tree *treeBuilder) command.LeafNode {
	leaf := tree.ownLeaf(VerbAdd, contracts.EffectWrite, gateAsk(), c.add)
	return declareAddParams(leaf, c.connector()).
		Bound(connectors.SignInWait + connectors.WithdrawWait).
		Reconciled(false)
}

func terminalAddLeaf(conn *connector.Connector) (command.LeafNode, error) {
	name, err := command.ParseName(VerbAdd)
	if err != nil {
		return command.LeafNode{}, err
	}
	leaf := declareAddParams(command.Leaf(name, contracts.EffectWrite, cli.ParseOnly).Role(contracts.RoleOperator), conn)
	for _, setting := range connectors.SecretSettings(conn) {
		leaf = leaf.ValueParam(SecretEnvParam(setting.Key), "", false)
	}
	return leaf, nil
}

// ParseTerminalAdd analyses the arguments of an add run from a terminal against the declaration of connector, without any daemon state.
func ParseTerminalAdd(messages *clitext.Messages, conn *connector.Connector, args []string) (command.Input, error) {
	node, err := terminalAddLeaf(conn)
	if err != nil {
		return command.Input{}, err
	}
	_, input, err := cli.ParseNode(messages, node, append([]string{VerbAdd}, cli.BareSwitches(args, ParamDefault)...))
	return input, err
}

// TerminalAdd returns the command that adds what request asks for from a terminal of the operator.
func TerminalAdd(family string, request connectors.AddRequest) string {
	words := []string{"herrscher", family, VerbAdd, request.Name.String(), "--" + ParamKind, request.Kind.Name}
	if len(request.Folders) > 0 {
		words = append(words, "--"+ParamFolders, shellquote.Word(strings.Join(request.Folders, ",")))
	}
	if request.Access != connectors.AccessNone {
		words = append(words, "--"+ParamAgents, request.Access.String())
	}
	for _, setting := range request.Settings {
		words = append(words, "--"+setting.Key, shellquote.Word(setting.Value))
	}
	if request.Default {
		words = append(words, "--"+ParamDefault)
	}
	return strings.Join(words, " ")
}

func (c *Commands) refuseUndeclaredAddFlags(args []string) error {
	declared := []string{paramName, ParamKind, ParamFolders, ParamAgents, ParamDefault, paramJSON}
	for _, setting := range connectors.PlainSettings(c.connector()) {
		declared = append(declared, setting.Key)
	}
	for _, token := range args {
		if !strings.HasPrefix(token, "-") {
			continue
		}
		flag, _, _ := strings.Cut(strings.TrimLeft(token, "-"), "=")
		if !slices.Contains(declared, flag) {
			return errAddParameter
		}
	}
	return nil
}

func (c *Commands) addForm(input command.Input) (connectors.AddForm, error) {
	name, rest := strings.TrimSpace(input.Get(paramName)), input.Rest
	if name == "" && len(rest) > 0 {
		name, rest = rest[0], rest[1:]
	}
	if len(rest) > 0 {
		return connectors.AddForm{}, errAddParameter
	}
	form := connectors.AddForm{
		Name: name, Kind: input.Get(ParamKind), Folders: input.Get(ParamFolders), Agents: input.Get(ParamAgents),
		Settings: make(map[string]string), Default: input.Bool(ParamDefault),
	}
	for _, setting := range connectors.PlainSettings(c.connector()) {
		form.Settings[setting.Key] = input.Get(setting.Key)
	}
	return form, nil
}

func (c *Commands) guardAdd(ctx context.Context, session string, input command.Input, args []string) error {
	if err := c.refuseUndeclaredAddFlags(args); err != nil {
		return err
	}
	form, err := c.addForm(input)
	if err != nil {
		return err
	}
	caller, err := c.sessionCaller(session)
	if err != nil {
		return err
	}
	return c.needs.Enrolment.Review(ctx, caller, form)
}

func (c *Commands) add(ctx context.Context, input command.Input) (contracts.Result, error) {
	caller, err := c.caller(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	form, err := c.addForm(input)
	if err != nil {
		return contracts.Result{}, err
	}
	enrolled, err := c.needs.Enrolment.Enrol(ctx, caller, form)
	if err != nil {
		return contracts.Result{}, err
	}
	instance := enrolled.Instance
	params := clitext.Params{clitext.ParamInstance: instance.Name, clitext.ParamKind: instance.Kind}
	if enrolled.Asked {
		return contracts.DataResult(c.text(ctx, clitext.HostConnectorAddRequested, params)), nil
	}
	params[clitext.ParamAccess] = instance.Default.String()
	return contracts.DataResult(c.text(ctx, clitext.HostConnectorSignedIn, params)), nil
}
