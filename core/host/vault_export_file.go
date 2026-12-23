package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
)

// VaultVerbExport is the verb of the vault export command.
const VaultVerbExport = "export"

// ExportVaultFile writes the armored export to the file named by --out on this machine. It refuses an existing path before the daemon is asked, and reports handled false when no daemon answers so that the caller can report it.
func ExportVaultFile(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, forward func(context.Context, []string) (string, bool, error), input contracts.Input) (string, bool, error) {
	out, given := input.Lookup(VaultParamOut)
	if !given {
		return "", false, nil
	}
	recipient := input.Get(VaultParamTo)
	if _, parseErr := vault.ParseExportRecipient(recipient); parseErr != nil {
		return "", true, parseErr
	}
	if out == "" {
		return "", true, fmt.Errorf("%w: empty path", vault.ErrExportWrite)
	}
	path, absErr := filepath.Abs(out)
	if absErr != nil {
		return "", true, fmt.Errorf("%w: %w", vault.ErrExportWrite, absErr)
	}
	if existErr := refuseExistingExport(path); existErr != nil {
		return "", true, existErr
	}
	argv := append([]string{nsVault, VaultVerbExport}, cli.FlagArg(VaultParamTo, recipient)...)
	armored, answered, forwardErr := forward(ctx, argv)
	if !answered {
		return "", false, nil
	}
	if forwardErr != nil {
		return "", true, forwardErr
	}
	if writeErr := writeExportFile(path, armored); writeErr != nil {
		return "", true, writeErr
	}
	reply, textErr := cliMessages.Text(lang, clitext.HostVaultExport, clitext.Params{clitext.ParamVaultPath: path})
	return reply, true, textErr
}

func refuseExistingExport(path string) error {
	_, err := os.Lstat(path)
	switch {
	case err == nil:
		return vault.ErrExportExists
	case errors.Is(err, fs.ErrNotExist):
		return nil
	default:
		return fmt.Errorf("%w: %w", vault.ErrExportWrite, err)
	}
}

func writeExportFile(path, armored string) error {
	file, err := createExportFile(path)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(armored)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return errors.Join(fmt.Errorf("%w: %w", vault.ErrExportWrite, err), os.Remove(path))
	}
	return nil
}

func createExportFile(path string) (*os.File, error) {
	file, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_CREATE|os.O_EXCL, exportFileMode)
	switch {
	case errors.Is(err, fs.ErrExist):
		return nil, fmt.Errorf("%s: %w", path, vault.ErrExportExists)
	case err != nil:
		return nil, fmt.Errorf("%w: %w", vault.ErrExportWrite, err)
	}
	return file, nil
}
