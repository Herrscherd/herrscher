package vaultcmd

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
)

// Keeper changes and reads the vault of this machine, and answers in the language Language returns.
type Keeper struct {
	Messages *clitext.Messages
	Language func() i18n.Language
}

// Edit runs run on the vault and saves what it changed. It creates a missing vault when create is set, and returns the reply of run.
func (k Keeper) Edit(ctx context.Context, create bool, run func(*vault.Editor) (string, error)) (string, error) {
	var reply string
	err := vault.Edit(ctx, vault.DefaultDir(), create, func(opened *vault.Editor) error {
		text, runErr := run(opened)
		reply = text
		return runErr
	})
	if err != nil {
		return "", k.failure(err)
	}
	return reply, nil
}

func (k Keeper) read(ctx context.Context, run func(*vault.Vault) (string, error)) (string, error) {
	var reply string
	err := vault.Read(ctx, vault.DefaultDir(), func(opened *vault.Vault) error {
		text, runErr := run(opened)
		reply = text
		return runErr
	})
	if err != nil {
		return "", k.failure(err)
	}
	return reply, nil
}

// Reply returns the text of key, followed by where the key of the vault is kept.
func (k Keeper) Reply(key clitext.Key, params clitext.Params, home vault.KeyHome) (string, error) {
	reply, err := k.text(key, params)
	if err != nil {
		return "", err
	}
	keyLines, err := k.keyLines(home)
	if err != nil {
		return "", err
	}
	return strings.Join(append([]string{reply}, keyLines...), "\n"), nil
}

func (k Keeper) text(key clitext.Key, params clitext.Params) (string, error) {
	return k.Messages.Text(k.Language(), key, params)
}

func (k Keeper) keyLines(home vault.KeyHome) ([]string, error) {
	place, err := k.keyPlace(home)
	if err != nil {
		return nil, err
	}
	if home.Fallback == nil {
		return []string{place}, nil
	}
	reason, err := k.keyFallback(home.Fallback)
	if err != nil {
		return nil, err
	}
	return []string{place, reason}, nil
}

func (k Keeper) keyPlace(home vault.KeyHome) (string, error) {
	if home.Keyring {
		return k.text(clitext.HostVaultKeyKeyring, clitext.Params{clitext.ParamVaultAccount: home.Account})
	}
	return k.text(clitext.HostVaultKeyFile, clitext.Params{clitext.ParamVaultPath: home.Path})
}

func (k Keeper) keyFallback(reason error) (string, error) {
	switch {
	case errors.Is(reason, vault.ErrKeyringTimeout):
		return k.text(clitext.HostVaultKeyringTimeout, nil)
	case errors.Is(reason, vault.ErrKeyEncoding), errors.Is(reason, vault.ErrKeyLength):
		return k.text(clitext.HostVaultKeyringUnreadable, nil)
	default:
		return k.text(clitext.HostVaultKeyringUnavailable, nil)
	}
}

func (k Keeper) keyExpected(home vault.KeyHome) (string, error) {
	if home.Keyring {
		return k.text(clitext.HostVaultKeyExpectKeyring, clitext.Params{clitext.ParamVaultAccount: home.Account})
	}
	return k.text(clitext.HostVaultKeyExpectFile, clitext.Params{clitext.ParamVaultPath: home.Path})
}

func (k Keeper) failure(err error) error {
	var absent vault.KeyAbsentError
	if !errors.As(err, &absent) {
		return err
	}
	place, textErr := k.keyExpected(absent.Home)
	if textErr != nil {
		return textErr
	}
	failure := k.Messages.Failure(k.Language(), err, clitext.HostVaultKeyAbsent, clitext.Params{clitext.ParamVaultPlace: place})
	if absent.Home.Fallback == nil {
		return failure
	}
	reason, reasonErr := k.keyFallback(absent.Home.Fallback)
	if reasonErr != nil {
		return reasonErr
	}
	return fmt.Errorf("%w\n%s", failure, reason)
}

func (k Keeper) list(home vault.KeyHome, infos []vault.Info) (string, error) {
	lines, err := k.keyLines(home)
	if err != nil {
		return "", err
	}
	if len(infos) == 0 {
		empty, emptyErr := k.text(clitext.HostVaultListEmpty, nil)
		if emptyErr != nil {
			return "", emptyErr
		}
		return strings.Join(append(lines, empty), "\n"), nil
	}
	for _, info := range infos {
		row, rowErr := k.text(clitext.HostVaultListRow, clitext.Params{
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
