// Package settingscmd serves the commands that read and change what the operator sets for the daemon: env, config, settings and set.
package settingscmd

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	paramKey   = "key"
	paramValue = "value"
	verbGet    = "get"
	verbSet    = "set"
	verbUnset  = "unset"
)

// VaultVoice words what happened to a value kept in the vault.
type VaultVoice interface {
	Reply(key clitext.Key, params clitext.Params, home vault.KeyHome) (string, error)
	Failure(err error) error
}

// Needs is what the commands run on. AskOperator carries to the operator of a session its request for a variable, and refuses when nobody would read it.
type Needs struct {
	Messages    *clitext.Messages
	Language    func() i18n.Language
	Variables   *settings.Variables
	Plugins     *settings.Plugins
	Config      *settings.Config
	Daemon      *settings.Daemon
	Vault       func(lang i18n.Language) VaultVoice
	AskOperator func(session, key, reason string) error
}

type commands struct{ Needs }

// Mount adds the env, config, settings and set families to reg.
func Mount(reg *cli.Registry, needs Needs) error {
	run := commands{Needs: needs}
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	families := []contracts.TreeNode{run.envFamily(name), run.configFamily(name), run.settingsFamily(name), run.setFamily(name)}
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	return reg.MountNative(families...)
}

func (c commands) keptIn(kept settings.Kept, inFile, inVault clitext.Key) (string, error) {
	lang := c.Language()
	if kept.InVault {
		return c.Vault(lang).Reply(inVault, clitext.Params{clitext.ParamKey: kept.Key}, kept.Home)
	}
	return c.Messages.Text(lang, inFile, clitext.Params{clitext.ParamKey: kept.Key, clitext.ParamPath: kept.Path})
}
