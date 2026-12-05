package host

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
)

const verbExport = "export"

type exportFileRequest struct {
	recipient string
	out       string
}

// ExportVaultFile writes to the file named by --out on this machine the armored export the daemon answers for args, after refusing an existing path before the daemon is asked. handled is false when args name no --out file, or when no daemon answers, and the caller forwards them unchanged.
func ExportVaultFile(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, forward func(context.Context, []string) (string, bool, error), args []string) (string, bool, error) {
	request, ok := parseExportFileArgs(args)
	if !ok {
		return "", false, nil
	}
	if _, parseErr := vault.ParseExportRecipient(request.recipient); parseErr != nil {
		return "", true, parseErr
	}
	path, absErr := filepath.Abs(request.out)
	if absErr != nil {
		return "", true, fmt.Errorf("%w: %w", vault.ErrExportWrite, absErr)
	}
	if existErr := refuseExistingExport(path); existErr != nil {
		return "", true, existErr
	}
	armored, answered, forwardErr := forward(ctx, []string{nsVault, verbExport, "--" + paramVaultTo, request.recipient})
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

func parseExportFileArgs(args []string) (exportFileRequest, bool) {
	if len(args) == 0 || args[0] != verbExport {
		return exportFileRequest{}, false
	}
	flags := flag.NewFlagSet(nsVault+" "+verbExport, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	recipient := flags.String(paramVaultTo, "", "")
	out := flags.String(paramVaultOut, "", "")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() > 0 {
		return exportFileRequest{}, false
	}
	outGiven := false
	flags.Visit(func(set *flag.Flag) {
		outGiven = outGiven || set.Name == paramVaultOut
	})
	if !outGiven || *out == "" || *recipient == "" {
		return exportFileRequest{}, false
	}
	return exportFileRequest{recipient: *recipient, out: *out}, true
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
