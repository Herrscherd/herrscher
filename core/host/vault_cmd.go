package host

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
	"golang.org/x/term"
)

const (
	nsVault          = "vault"
	paramVaultType   = "type"
	defaultVaultType = "secret"
	maxSecretBytes   = 64 << 10
)

type vaultLock struct {
	mu sync.Mutex
}

type secretSource struct {
	in     io.Reader
	prompt io.Writer
}

func consoleSecrets() secretSource {
	return secretSource{in: os.Stdin, prompt: os.Stderr}
}

func vaultVerbs(cliMessages *clitext.Messages, lang languageSource, secrets secretSource) []contracts.Cmd {
	lock := &vaultLock{}
	return []contracts.Cmd{
		vaultSetVerb(cliMessages, lang, lock, secrets),
		vaultRemoveVerb(cliMessages, lang, lock),
		vaultRotateVerb(cliMessages, lang, lock),
		vaultListVerb(cliMessages, lang, lock),
	}
}

func vaultSetVerb(cliMessages *clitext.Messages, lang languageSource, lock *vaultLock, secrets secretSource) contracts.Cmd {
	return contracts.New(nsVault, "set").
		Help(clitext.CmdHelpVaultSet).
		Param(paramName, clitext.CmdParamVaultName, true).
		ValueParam(paramVaultType, clitext.CmdParamVaultType, false).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			name := strings.TrimSpace(input.Get(paramName))
			kind := strings.TrimSpace(input.Get(paramVaultType))
			if kind == "" {
				kind = defaultVaultType
			}
			value, err := secrets.read(cliMessages, lang())
			if err != nil {
				return contracts.Result{}, err
			}
			return cli.Data(withVault(lock, func() (string, error) {
				opened, err := vault.OpenForWrite(vault.DefaultDir())
				if err != nil {
					return "", vaultFailure(cliMessages, lang(), err)
				}
				if err := opened.Set(name, kind, value); err != nil {
					return "", err
				}
				return vaultReply(cliMessages, lang(), clitext.HostVaultSet, clitext.Params{clitext.ParamName: name}, opened.Home())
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
					return "", vaultFailure(cliMessages, lang(), err)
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
					return "", vaultFailure(cliMessages, lang(), err)
				}
				if err := opened.Rotate(); err != nil {
					return "", err
				}
				return vaultReply(cliMessages, lang(), clitext.HostVaultRotate, nil, opened.Home())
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
					return "", vaultFailure(cliMessages, lang(), err)
				}
				return renderVaultList(cliMessages, lang(), opened.List())
			}))
		})
}

func (s secretSource) read(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	if console, ok := s.in.(*os.File); ok && term.IsTerminal(int(console.Fd())) {
		return s.readHidden(cliMessages, lang, console)
	}
	data, err := io.ReadAll(io.LimitReader(s.in, maxSecretBytes+1))
	if err != nil {
		return "", cliMessages.Failure(lang, err, clitext.HostVaultValueRead, nil)
	}
	if len(data) > maxSecretBytes {
		return "", cliMessages.Failure(lang, errSecretTooLarge(cliMessages, lang), clitext.HostVaultValueTooLarge, nil)
	}
	return strings.TrimRight(string(data), "\r\n"), nil
}

func (s secretSource) readHidden(cliMessages *clitext.Messages, lang i18n.Language, console *os.File) (string, error) {
	prompt, err := cliMessages.Text(lang, clitext.HostVaultValuePrompt, nil)
	if err != nil {
		return "", err
	}
	if _, err := io.WriteString(s.prompt, prompt); err != nil {
		return "", err
	}
	secret, err := term.ReadPassword(int(console.Fd()))
	if _, newlineErr := io.WriteString(s.prompt, "\n"); newlineErr != nil {
		return "", errors.Join(err, newlineErr)
	}
	if err != nil {
		return "", cliMessages.Failure(lang, err, clitext.HostVaultValueRead, nil)
	}
	return string(secret), nil
}

func errSecretTooLarge(cliMessages *clitext.Messages, lang i18n.Language) error {
	text, err := cliMessages.Text(lang, clitext.HostVaultValueTooLarge, nil)
	if err != nil {
		return err
	}
	return errors.New(text)
}

func vaultReply(cliMessages *clitext.Messages, lang i18n.Language, key clitext.Key, params clitext.Params, home vault.KeyHome) (string, error) {
	reply, err := cliMessages.Text(lang, key, params)
	if err != nil {
		return "", err
	}
	place, err := keyPlaceLine(cliMessages, lang, home)
	if err != nil {
		return "", err
	}
	return reply + "\n" + place, nil
}

func keyPlaceLine(cliMessages *clitext.Messages, lang i18n.Language, home vault.KeyHome) (string, error) {
	if home.Keyring {
		return cliMessages.Text(lang, clitext.HostVaultKeyKeyring, clitext.Params{clitext.ParamVaultAccount: home.Account})
	}
	return cliMessages.Text(lang, clitext.HostVaultKeyFile, clitext.Params{clitext.ParamVaultPath: home.Path})
}

func vaultFailure(cliMessages *clitext.Messages, lang i18n.Language, err error) error {
	if errors.Is(err, vault.ErrKeyAbsent) {
		return cliMessages.Failure(lang, err, clitext.HostVaultKeyAbsent, nil)
	}
	return err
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
