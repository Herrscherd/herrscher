package vaultcmd

import (
	"bytes"
	"context"
	"errors"

	"filippo.io/age"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/vault"
)

// The words of vault export, which the client reads itself to write the file on its own machine.
const (
	VerbExport = "export"
	ParamTo    = "to"
	ParamOut   = "out"
)

const maxExportBytes = 4 << 20

// ErrExportOut reports a vault export the daemon was asked to write to a file.
var ErrExportOut = localized.NewSentinel(clitext.HostFaultVaultExportOut, "the export file is written by the client; the daemon does not write files for vault export --out")

func exportLeaf(path command.Name, run func(context.Context, command.Input) (contracts.Result, error)) command.LeafNode {
	return command.Leaf(path, contracts.EffectAdmin, run).Role(contracts.RoleOwner).HumanDecides(cli.AlwaysHuman).Access(resource).
		Param(ParamTo, clitext.CmdParamVaultTo, true).
		ValueParam(ParamOut, clitext.CmdParamVaultOut, false)
}

// ParseExport reads the arguments of vault export, after the verb, against the declaration of the command, without any daemon state.
func ParseExport(messages *clitext.Messages, args []string) (command.Input, error) {
	name, err := command.ParseName(VerbExport)
	if err != nil {
		return command.Input{}, err
	}
	return cli.ParseLeaf(messages, FamilyName, VerbExport, exportLeaf(name, cli.ParseOnly), args)
}

func (c commands) exportRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	if _, given := input.Lookup(ParamOut); given {
		return contracts.Result{}, ErrExportOut
	}
	recipient, err := vault.ParseExportRecipient(input.Get(ParamTo))
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(c.keeper().edit(ctx, false, func(opened *vault.Editor) (string, error) {
		return exportArmored(&opened.Vault, recipient, maxExportBytes)
	}))
}

type exportBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *exportBuffer) Write(chunk []byte) (int, error) {
	if b.buf.Len()+len(chunk) > b.limit {
		return 0, vault.ErrExportTooLarge
	}
	return b.buf.Write(chunk)
}

func exportArmored(opened *vault.Vault, recipient age.Recipient, limit int) (string, error) {
	armored := &exportBuffer{limit: limit}
	if err := opened.Export(armored, recipient); err != nil {
		if errors.Is(err, vault.ErrExportTooLarge) {
			return "", vault.ErrExportTooLarge
		}
		return "", err
	}
	return armored.buf.String(), nil
}
