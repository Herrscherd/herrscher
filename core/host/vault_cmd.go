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
	nsVault        = "vault"
	paramVaultType = "type"
	// VaultParamTo is the --to param of vault export, the recipient of the file.
	VaultParamTo = "to"
	// VaultParamOut is the --out param of vault export, the file written.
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
	messages *clitext.Messages
	lang     languageSource
	secrets  secretSource
}

func mountVaultFamily(reg *cli.Registry, messages *clitext.Messages, lang languageSource, secrets secretSource) error {
	family := vaultFamily{messages: messages, lang: lang, secrets: secrets}
	node, err := family.node()
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func (v vaultFamily) node() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsVault), contracts.RoleOwner,
		contracts.Leaf(name("set"), contracts.EffectAdmin, v.setRun).HumanDecides(cli.AlwaysHuman).Access(vaultResource).
			Param(paramName, clitext.CmdParamVaultName, true).
			ValueParam(paramVaultType, clitext.CmdParamVaultType, false),
		contracts.Leaf(name("rm"), contracts.EffectAdmin, v.removeRun).HumanDecides(cli.AlwaysHuman).Access(vaultResource).
			Param(paramName, clitext.CmdParamVaultName, true),
		contracts.Leaf(name("rotate"), contracts.EffectAdmin, v.rotateRun).HumanDecides(cli.AlwaysHuman).Access(vaultResource),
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
	value, err := v.secrets.read(v.messages, v.lang())
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(editVault(ctx, v.messages, v.lang(), true, func(opened *vault.Editor) (string, error) {
		if err := opened.Set(name, kind, value); err != nil {
			return "", err
		}
		return vaultReply(v.messages, v.lang(), clitext.HostVaultSet, clitext.Params{clitext.ParamName: name}, opened.Home())
	}))
}

func (v vaultFamily) removeRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := strings.TrimSpace(input.Get(paramName))
	return cli.Data(editVault(ctx, v.messages, v.lang(), false, func(opened *vault.Editor) (string, error) {
		if err := opened.Remove(name); err != nil {
			return "", err
		}
		return vaultReply(v.messages, v.lang(), clitext.HostVaultRemove, clitext.Params{clitext.ParamName: name}, opened.Home())
	}))
}

func (v vaultFamily) rotateRun(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	return cli.Data(editVault(ctx, v.messages, v.lang(), false, func(opened *vault.Editor) (string, error) {
		if err := opened.Rotate(ctx); err != nil {
			return "", err
		}
		return vaultReply(v.messages, v.lang(), clitext.HostVaultRotate, nil, opened.Home())
	}))
}

func (v vaultFamily) listRun(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	return cli.Data(readVault(ctx, v.messages, v.lang(), func(opened *vault.Vault) (string, error) {
		return renderVaultList(v.messages, v.lang(), opened.Home(), opened.List())
	}))
}

func vaultExportLeaf(path contracts.Name, run func(context.Context, contracts.Input) (contracts.Result, error)) contracts.LeafNode {
	return contracts.Leaf(path, contracts.EffectAdmin, run).Role(contracts.RoleOwner).HumanDecides(cli.AlwaysHuman).Access(vaultResource).
		Param(VaultParamTo, clitext.CmdParamVaultTo, true).
		ValueParam(VaultParamOut, clitext.CmdParamVaultOut, false)
}

// ParseVaultExport analyses the arguments of vault export, after the verb, against the declaration of the export leaf, without any daemon state.
func ParseVaultExport(messages *clitext.Messages, args []string) (contracts.Input, error) {
	name, err := contracts.ParseName(VaultVerbExport)
	if err != nil {
		return contracts.Input{}, err
	}
	return cli.ParseLeaf(messages, nsVault, VaultVerbExport, vaultExportLeaf(name, cli.ParseOnly), args)
}

func (v vaultFamily) exportRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	if _, given := input.Lookup(VaultParamOut); given {
		return contracts.Result{}, errVaultExportOut
	}
	recipient, err := vault.ParseExportRecipient(input.Get(VaultParamTo))
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(editVault(ctx, v.messages, v.lang(), false, func(opened *vault.Editor) (string, error) {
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

func editVault(ctx context.Context, messages *clitext.Messages, lang i18n.Language, create bool, run func(*vault.Editor) (string, error)) (string, error) {
	var reply string
	err := vault.Edit(ctx, vault.DefaultDir(), create, func(opened *vault.Editor) error {
		text, runErr := run(opened)
		reply = text
		return runErr
	})
	if err != nil {
		return "", vaultFailure(messages, lang, err)
	}
	return reply, nil
}

func readVault(ctx context.Context, messages *clitext.Messages, lang i18n.Language, run func(*vault.Vault) (string, error)) (string, error) {
	var reply string
	err := vault.Read(ctx, vault.DefaultDir(), func(opened *vault.Vault) error {
		text, runErr := run(opened)
		reply = text
		return runErr
	})
	if err != nil {
		return "", vaultFailure(messages, lang, err)
	}
	return reply, nil
}

func (s secretSource) read(messages *clitext.Messages, lang i18n.Language) (string, error) {
	if console, ok := s.in.(*os.File); ok && term.IsTerminal(int(console.Fd())) {
		return s.readHidden(messages, lang, console)
	}
	secret, err := readBoundedLine(s.in, maxSecretBytes)
	switch {
	case errors.Is(err, bufio.ErrTooLong):
		return "", messages.Failure(lang, bufio.ErrTooLong, clitext.HostVaultValueTooLarge, nil)
	case err != nil:
		return "", messages.Failure(lang, err, clitext.HostVaultValueRead, nil)
	}
	return string(secret), nil
}

func (s secretSource) readHidden(messages *clitext.Messages, lang i18n.Language, console *os.File) (string, error) {
	prompt, err := messages.Text(lang, clitext.HostVaultValuePrompt, nil)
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
		return "", messages.Failure(lang, bufio.ErrTooLong, clitext.HostVaultValueTooLarge, nil)
	case readErr != nil:
		return "", messages.Failure(lang, readErr, clitext.HostVaultValueRead, nil)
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

func vaultReply(messages *clitext.Messages, lang i18n.Language, key clitext.Key, params clitext.Params, home vault.KeyHome) (string, error) {
	reply, err := messages.Text(lang, key, params)
	if err != nil {
		return "", err
	}
	keyLines, err := keyLinesOf(messages, lang, home)
	if err != nil {
		return "", err
	}
	return strings.Join(append([]string{reply}, keyLines...), "\n"), nil
}

func keyLinesOf(messages *clitext.Messages, lang i18n.Language, home vault.KeyHome) ([]string, error) {
	place, err := keyPlaceLine(messages, lang, home)
	if err != nil {
		return nil, err
	}
	if home.Fallback == nil {
		return []string{place}, nil
	}
	reason, err := keyFallbackLine(messages, lang, home.Fallback)
	if err != nil {
		return nil, err
	}
	return []string{place, reason}, nil
}

func keyPlaceLine(messages *clitext.Messages, lang i18n.Language, home vault.KeyHome) (string, error) {
	if home.Keyring {
		return messages.Text(lang, clitext.HostVaultKeyKeyring, clitext.Params{clitext.ParamVaultAccount: home.Account})
	}
	return messages.Text(lang, clitext.HostVaultKeyFile, clitext.Params{clitext.ParamVaultPath: home.Path})
}

func keyFallbackLine(messages *clitext.Messages, lang i18n.Language, reason error) (string, error) {
	switch {
	case errors.Is(reason, vault.ErrKeyringTimeout):
		return messages.Text(lang, clitext.HostVaultKeyringTimeout, nil)
	case errors.Is(reason, vault.ErrKeyEncoding), errors.Is(reason, vault.ErrKeyLength):
		return messages.Text(lang, clitext.HostVaultKeyringUnreadable, nil)
	default:
		return messages.Text(lang, clitext.HostVaultKeyringUnavailable, nil)
	}
}

func keyExpectLine(messages *clitext.Messages, lang i18n.Language, home vault.KeyHome) (string, error) {
	if home.Keyring {
		return messages.Text(lang, clitext.HostVaultKeyExpectKeyring, clitext.Params{clitext.ParamVaultAccount: home.Account})
	}
	return messages.Text(lang, clitext.HostVaultKeyExpectFile, clitext.Params{clitext.ParamVaultPath: home.Path})
}

func vaultFailure(messages *clitext.Messages, lang i18n.Language, err error) error {
	var absent vault.KeyAbsentError
	if !errors.As(err, &absent) {
		return err
	}
	place, textErr := keyExpectLine(messages, lang, absent.Home)
	if textErr != nil {
		return textErr
	}
	failure := messages.Failure(lang, err, clitext.HostVaultKeyAbsent, clitext.Params{clitext.ParamVaultPlace: place})
	if absent.Home.Fallback == nil {
		return failure
	}
	reason, reasonErr := keyFallbackLine(messages, lang, absent.Home.Fallback)
	if reasonErr != nil {
		return reasonErr
	}
	return fmt.Errorf("%w\n%s", failure, reason)
}

func renderVaultList(messages *clitext.Messages, lang i18n.Language, home vault.KeyHome, infos []vault.Info) (string, error) {
	lines, err := keyLinesOf(messages, lang, home)
	if err != nil {
		return "", err
	}
	if len(infos) == 0 {
		empty, emptyErr := messages.Text(lang, clitext.HostVaultListEmpty, nil)
		if emptyErr != nil {
			return "", emptyErr
		}
		return strings.Join(append(lines, empty), "\n"), nil
	}
	for _, info := range infos {
		row, rowErr := messages.Text(lang, clitext.HostVaultListRow, clitext.Params{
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
