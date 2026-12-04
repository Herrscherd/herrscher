package host

import (
	"context"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	nsVault          = "vault"
	paramVaultValue  = "value"
	paramVaultType   = "type"
	defaultVaultType = "secret"
)

type vaultLock struct {
	mu sync.Mutex
}

func vaultVerbs(cliMessages *clitext.Messages, lang languageSource) []contracts.Cmd {
	lock := &vaultLock{}
	return []contracts.Cmd{
		vaultSetVerb(cliMessages, lang, lock),
		vaultRemoveVerb(cliMessages, lang, lock),
		vaultRotateVerb(cliMessages, lang, lock),
		vaultListVerb(cliMessages, lang, lock),
	}
}

func vaultSetVerb(cliMessages *clitext.Messages, lang languageSource, lock *vaultLock) contracts.Cmd {
	return contracts.New(nsVault, "set").
		Help(clitext.CmdHelpVaultSet).
		Param(paramName, clitext.CmdParamVaultName, true).
		Param(paramVaultValue, clitext.CmdParamVaultValue, true).
		ValueParam(paramVaultType, clitext.CmdParamVaultType, false).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			name := strings.TrimSpace(input.Get(paramName))
			kind := strings.TrimSpace(input.Get(paramVaultType))
			if kind == "" {
				kind = defaultVaultType
			}
			return cli.Data(withVault(lock, func() (string, error) {
				opened, err := vault.OpenForWrite(vault.DefaultDir())
				if err != nil {
					return "", err
				}
				if err := opened.Set(name, kind, input.Get(paramVaultValue)); err != nil {
					return "", err
				}
				return cliMessages.Text(lang(), clitext.HostVaultSet, clitext.Params{clitext.ParamName: name})
			}))
		})
}

func vaultRemoveVerb(cliMessages *clitext.Messages, lang languageSource, lock *vaultLock) contracts.Cmd {
	return contracts.New(nsVault, "rm").
		Help(clitext.CmdHelpVaultRemove).
		Param(paramName, clitext.CmdParamVaultName, true).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			name := strings.TrimSpace(input.Get(paramName))
			return cli.Data(withVault(lock, func() (string, error) {
				opened, err := vault.Open(vault.DefaultDir())
				if err != nil {
					return "", err
				}
				if err := opened.Remove(name); err != nil {
					return "", err
				}
				return cliMessages.Text(lang(), clitext.HostVaultRemove, clitext.Params{clitext.ParamName: name})
			}))
		})
}

func vaultRotateVerb(cliMessages *clitext.Messages, lang languageSource, lock *vaultLock) contracts.Cmd {
	return contracts.New(nsVault, "rotate").
		Help(clitext.CmdHelpVaultRotate).
		Do(func(_ context.Context, _ contracts.Input) (contracts.Result, error) {
			return cli.Data(withVault(lock, func() (string, error) {
				opened, err := vault.Open(vault.DefaultDir())
				if err != nil {
					return "", err
				}
				if err := opened.Rotate(); err != nil {
					return "", err
				}
				return cliMessages.Text(lang(), clitext.HostVaultRotate, nil)
			}))
		})
}

func vaultListVerb(cliMessages *clitext.Messages, lang languageSource, lock *vaultLock) contracts.Cmd {
	return contracts.New(nsVault, "list").
		Help(clitext.CmdHelpVaultList).
		Do(func(_ context.Context, _ contracts.Input) (contracts.Result, error) {
			return cli.Data(withVault(lock, func() (string, error) {
				opened, err := vault.Open(vault.DefaultDir())
				if err != nil {
					return "", err
				}
				return renderVaultList(cliMessages, lang(), opened.List())
			}))
		})
}

func renderVaultList(cliMessages *clitext.Messages, lang i18n.Language, infos []vault.Info) (string, error) {
	if len(infos) == 0 {
		return cliMessages.Text(lang, clitext.HostVaultListEmpty, nil)
	}
	rows := make([]string, 0, len(infos))
	for _, info := range infos {
		row, err := cliMessages.Text(lang, clitext.HostVaultListRow, clitext.Params{
			clitext.ParamName:         info.Name,
			clitext.ParamVaultType:    info.Type,
			clitext.ParamVaultUpdated: info.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
		if err != nil {
			return "", err
		}
		rows = append(rows, row)
	}
	return strings.Join(rows, "\n"), nil
}

func withVault(lock *vaultLock, run func() (string, error)) (string, error) {
	lock.mu.Lock()
	defer lock.mu.Unlock()
	return run()
}
