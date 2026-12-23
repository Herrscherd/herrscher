package host

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"filippo.io/age"
	"golang.org/x/term"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
)

// Parameter names of the vault command, shared by its declaration and the client parser.
const (
	nsVault          = "vault"
	paramVaultType   = "type"
	VaultParamTo     = "to"
	VaultParamOut    = "out"
	defaultVaultType = "secret"
	maxSecretBytes   = 64 << 10
	maxExportBytes   = 4 << 20
	ctrlC            = 0x03
	exportFileMode   = fs.FileMode(0o600)
)

type secretSource struct {
	in     io.Reader
	prompt io.Writer
}

func consoleSecrets() secretSource {
	return secretSource{in: os.Stdin, prompt: os.Stderr}
}

const vaultResource = contracts.Resource(nsVault)

type vaultFamily struct {
	cliMessages *clitext.Messages
	lang        languageSource
	secrets     secretSource
}

func mountVaultFamily(reg *cli.Registry, cliMessages *clitext.Messages, lang languageSource, secrets secretSource) error {
	family := vaultFamily{cliMessages: cliMessages, lang: lang, secrets: secrets}
	node, err := family.node()
	if err != nil {
		return err
	}
	return mountNative(reg, node)
}

func (v vaultFamily) node() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsVault), contracts.RoleOwner,
		contracts.Leaf(name("set"), contracts.EffectAdmin, v.setRun).HumanDecides(alwaysHuman).Access(vaultResource).
			Param(paramName, clitext.CmdParamVaultName, true).
			ValueParam(paramVaultType, clitext.CmdParamVaultType, false),
		contracts.Leaf(name("rm"), contracts.EffectAdmin, v.removeRun).HumanDecides(alwaysHuman).Access(vaultResource).
			Param(paramName, clitext.CmdParamVaultName, true),
		contracts.Leaf(name("rotate"), contracts.EffectAdmin, v.rotateRun).HumanDecides(alwaysHuman).Access(vaultResource),
		contracts.Leaf(name("list"), contracts.EffectRead, v.listRun),
		vaultExportLeaf(name(VaultVerbExport), v.exportRun),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (v vaultFamily) setRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := strings.TrimSpace(input.Get(paramName))
	kind := strings.TrimSpace(input.Get(paramVaultType))
	if kind == "" {
		kind = defaultVaultType
	}
	value, err := v.secrets.read(v.cliMessages, v.lang())
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(editVault(ctx, v.cliMessages, v.lang(), true, func(opened *vault.Editor) (string, error) {
		if err := opened.Set(name, kind, value); err != nil {
			return "", err
		}
		return vaultReply(v.cliMessages, v.lang(), clitext.HostVaultSet, clitext.Params{clitext.ParamName: name}, opened.Home())
	}))
}

func (v vaultFamily) removeRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := strings.TrimSpace(input.Get(paramName))
	return cli.Data(editVault(ctx, v.cliMessages, v.lang(), false, func(opened *vault.Editor) (string, error) {
		if err := opened.Remove(name); err != nil {
			return "", err
		}
		return vaultReply(v.cliMessages, v.lang(), clitext.HostVaultRemove, clitext.Params{clitext.ParamName: name}, opened.Home())
	}))
}

func (v vaultFamily) rotateRun(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	return cli.Data(editVault(ctx, v.cliMessages, v.lang(), false, func(opened *vault.Editor) (string, error) {
		if err := opened.Rotate(ctx); err != nil {
			return "", err
		}
		return vaultReply(v.cliMessages, v.lang(), clitext.HostVaultRotate, nil, opened.Home())
	}))
}

func (v vaultFamily) listRun(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	return cli.Data(readVault(ctx, v.cliMessages, v.lang(), func(opened *vault.Vault) (string, error) {
		return renderVaultList(v.cliMessages, v.lang(), opened.Home(), opened.List())
	}))
}

func vaultExportLeaf(path contracts.Name, run func(context.Context, contracts.Input) (contracts.Result, error)) contracts.LeafNode {
	return contracts.Leaf(path, contracts.EffectAdmin, run).Role(contracts.RoleOwner).HumanDecides(alwaysHuman).Access(vaultResource).
		Param(VaultParamTo, clitext.CmdParamVaultTo, true).
		ValueParam(VaultParamOut, clitext.CmdParamVaultOut, false)
}

// ParseVaultExport analyses the arguments of vault export, after the verb, against the declaration of the export leaf, without any daemon state.
func ParseVaultExport(messages *clitext.Messages, args []string) (contracts.Input, error) {
	name, err := contracts.ParseName(VaultVerbExport)
	if err != nil {
		return contracts.Input{}, err
	}
	family, err := contracts.ParseName(nsVault)
	if err != nil {
		return contracts.Input{}, err
	}
	node := contracts.Family(family, vaultExportLeaf(name, parseOnlyRun))
	_, input, err := cli.ParseNode(messages, node, append([]string{nsVault, VaultVerbExport}, args...))
	return input, err
}

func (v vaultFamily) exportRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	if _, given := input.Lookup(VaultParamOut); given {
		return contracts.Result{}, errVaultExportOut
	}
	recipient, err := vault.ParseExportRecipient(input.Get(VaultParamTo))
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(editVault(ctx, v.cliMessages, v.lang(), false, func(opened *vault.Editor) (string, error) {
		return exportArmored(&opened.Vault, recipient, maxExportBytes)
	}))
}

var errVaultExportOut = errors.New("vault export --out writes a file on the client, the daemon never writes it")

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

func editVault(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, create bool, run func(*vault.Editor) (string, error)) (string, error) {
	var reply string
	err := vault.Edit(ctx, vault.DefaultDir(), create, func(opened *vault.Editor) error {
		text, runErr := run(opened)
		reply = text
		return runErr
	})
	if err != nil {
		return "", vaultFailure(cliMessages, lang, err)
	}
	return reply, nil
}

func readVault(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, run func(*vault.Vault) (string, error)) (string, error) {
	var reply string
	err := vault.Read(ctx, vault.DefaultDir(), func(opened *vault.Vault) error {
		text, runErr := run(opened)
		reply = text
		return runErr
	})
	if err != nil {
		return "", vaultFailure(cliMessages, lang, err)
	}
	return reply, nil
}

func (s secretSource) read(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	if console, ok := s.in.(*os.File); ok && term.IsTerminal(int(console.Fd())) {
		return s.readHidden(cliMessages, lang, console)
	}
	secret, err := readBoundedLine(s.in, maxSecretBytes)
	switch {
	case errors.Is(err, bufio.ErrTooLong):
		return "", cliMessages.Failure(lang, bufio.ErrTooLong, clitext.HostVaultValueTooLarge, nil)
	case err != nil:
		return "", cliMessages.Failure(lang, err, clitext.HostVaultValueRead, nil)
	}
	return string(secret), nil
}

func (s secretSource) readHidden(cliMessages *clitext.Messages, lang i18n.Language, console *os.File) (string, error) {
	prompt, err := cliMessages.Text(lang, clitext.HostVaultValuePrompt, nil)
	if err != nil {
		return "", err
	}
	if _, err := io.WriteString(s.prompt, prompt); err != nil {
		return "", err
	}
	secret, readErr := readTerminalLine(console)
	if _, newlineErr := io.WriteString(s.prompt, "\n"); newlineErr != nil {
		return "", errors.Join(readErr, newlineErr)
	}
	switch {
	case errors.Is(readErr, bufio.ErrTooLong):
		return "", cliMessages.Failure(lang, bufio.ErrTooLong, clitext.HostVaultValueTooLarge, nil)
	case readErr != nil:
		return "", cliMessages.Failure(lang, readErr, clitext.HostVaultValueRead, nil)
	}
	return string(secret), nil
}

func readTerminalLine(console *os.File) ([]byte, error) {
	descriptor := int(console.Fd())
	state, err := term.MakeRaw(descriptor)
	if err != nil {
		return nil, err
	}
	secret, readErr := readBoundedLine(console, maxSecretBytes)
	return secret, errors.Join(readErr, term.Restore(descriptor, state))
}

func readBoundedLine(reader io.Reader, limit int) ([]byte, error) {
	var line []byte
	var one [1]byte
	for {
		count, err := reader.Read(one[:])
		if count == 1 {
			switch one[0] {
			case '\n', '\r':
				return line, nil
			case ctrlC:
				return nil, context.Canceled
			}
			if len(line) == limit {
				return nil, errors.Join(bufio.ErrTooLong, discardLine(reader))
			}
			line = append(line, one[0])
		}
		if errors.Is(err, io.EOF) {
			return line, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func discardLine(reader io.Reader) error {
	var one [1]byte
	for {
		count, err := reader.Read(one[:])
		if count == 1 && (one[0] == '\n' || one[0] == '\r' || one[0] == ctrlC) {
			return nil
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func vaultReply(cliMessages *clitext.Messages, lang i18n.Language, key clitext.Key, params clitext.Params, home vault.KeyHome) (string, error) {
	reply, err := cliMessages.Text(lang, key, params)
	if err != nil {
		return "", err
	}
	keyLines, err := keyLinesOf(cliMessages, lang, home)
	if err != nil {
		return "", err
	}
	return strings.Join(append([]string{reply}, keyLines...), "\n"), nil
}

func keyLinesOf(cliMessages *clitext.Messages, lang i18n.Language, home vault.KeyHome) ([]string, error) {
	place, err := keyPlaceLine(cliMessages, lang, home)
	if err != nil {
		return nil, err
	}
	if home.Fallback == nil {
		return []string{place}, nil
	}
	reason, err := keyFallbackLine(cliMessages, lang, home.Fallback)
	if err != nil {
		return nil, err
	}
	return []string{place, reason}, nil
}

func keyPlaceLine(cliMessages *clitext.Messages, lang i18n.Language, home vault.KeyHome) (string, error) {
	if home.Keyring {
		return cliMessages.Text(lang, clitext.HostVaultKeyKeyring, clitext.Params{clitext.ParamVaultAccount: home.Account})
	}
	return cliMessages.Text(lang, clitext.HostVaultKeyFile, clitext.Params{clitext.ParamVaultPath: home.Path})
}

func keyFallbackLine(cliMessages *clitext.Messages, lang i18n.Language, reason error) (string, error) {
	switch {
	case errors.Is(reason, vault.ErrKeyringTimeout):
		return cliMessages.Text(lang, clitext.HostVaultKeyringTimeout, nil)
	case errors.Is(reason, vault.ErrKeyEncoding), errors.Is(reason, vault.ErrKeyLength):
		return cliMessages.Text(lang, clitext.HostVaultKeyringUnreadable, nil)
	default:
		return cliMessages.Text(lang, clitext.HostVaultKeyringUnavailable, nil)
	}
}

func keyExpectLine(cliMessages *clitext.Messages, lang i18n.Language, home vault.KeyHome) (string, error) {
	if home.Keyring {
		return cliMessages.Text(lang, clitext.HostVaultKeyExpectKeyring, clitext.Params{clitext.ParamVaultAccount: home.Account})
	}
	return cliMessages.Text(lang, clitext.HostVaultKeyExpectFile, clitext.Params{clitext.ParamVaultPath: home.Path})
}

func vaultFailure(cliMessages *clitext.Messages, lang i18n.Language, err error) error {
	var absent vault.KeyAbsentError
	if !errors.As(err, &absent) {
		return err
	}
	place, textErr := keyExpectLine(cliMessages, lang, absent.Home)
	if textErr != nil {
		return textErr
	}
	failure := cliMessages.Failure(lang, err, clitext.HostVaultKeyAbsent, clitext.Params{clitext.ParamVaultPlace: place})
	if absent.Home.Fallback == nil {
		return failure
	}
	reason, reasonErr := keyFallbackLine(cliMessages, lang, absent.Home.Fallback)
	if reasonErr != nil {
		return reasonErr
	}
	return fmt.Errorf("%w\n%s", failure, reason)
}

func renderVaultList(cliMessages *clitext.Messages, lang i18n.Language, home vault.KeyHome, infos []vault.Info) (string, error) {
	lines, err := keyLinesOf(cliMessages, lang, home)
	if err != nil {
		return "", err
	}
	if len(infos) == 0 {
		empty, emptyErr := cliMessages.Text(lang, clitext.HostVaultListEmpty, nil)
		if emptyErr != nil {
			return "", emptyErr
		}
		return strings.Join(append(lines, empty), "\n"), nil
	}
	for _, info := range infos {
		row, rowErr := cliMessages.Text(lang, clitext.HostVaultListRow, clitext.Params{
			clitext.ParamName:         info.Name,
			clitext.ParamVaultType:    info.Type,
			clitext.ParamVaultUpdated: info.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
		if rowErr != nil {
			return "", rowErr
		}
		lines = append(lines, row)
	}
	return strings.Join(lines, "\n"), nil
}
