package host

import (
	"context"
	"errors"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
)

const (
	nsConfig   = "config"
	paramKey   = "key"
	paramValue = "value"
)

type editLock struct {
	mu    sync.Mutex
	paths map[string]*sync.Mutex
}

func newEditLock() *editLock {
	return &editLock{paths: make(map[string]*sync.Mutex)}
}

func (l *editLock) hold(path string) func() {
	l.mu.Lock()
	lock, ok := l.paths[path]
	if !ok {
		lock = &sync.Mutex{}
		l.paths[path] = lock
	}
	l.mu.Unlock()
	lock.Lock()
	return lock.Unlock
}

func configPathOr(path string) string {
	if path != "" {
		return path
	}
	return config.DefaultPath()
}

// LoadConfig reads the configuration at path, or the default one when path is empty. A value the daemon does not accept comes back read as its fallback and listed in Ignored; only a file it cannot read safely is an error.
func LoadConfig(messages *Messages, path string) (config.Config, error) {
	return loadHubConfig(messages.owner, path)
}

func loadHubConfig(messages *hostMessages, path string) (config.Config, error) {
	configured, err := config.Load(configPathOr(path))
	if err != nil {
		return config.Config{}, wrapHost(messages, err, msgServeConfig, nil)
	}
	return configured, nil
}

func fileVerbs(cliMessages *clitext.Messages, options Options, edits *editLock) ([]contracts.Cmd, error) {
	var decls cli.Declared
	decls.All(vaultVerbs(cliMessages, options.live.Get, consoleSecrets()))
	decls.All(settingsVerbs(cliMessages, options.live.Get, daemonEnvFile, edits, contracts.Default.Plugins))
	return decls.Result()
}

const configResource = contracts.Resource(nsConfig)

func configFamilyNode(cliMessages *clitext.Messages, lang languageSource, path func() string, edits *editLock) (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsConfig), contracts.RoleOperator,
		contracts.Leaf(name("get"), contracts.EffectRead, configGetRun(path)).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).
			ValueParam(paramKey, clitext.CmdParamConfigGetKey, false),
		contracts.Leaf(name("set"), contracts.EffectAdmin, configSetRun(cliMessages, lang, path, edits)).Stewards(contracts.SessionAsks).Access(configResource).
			Param(paramKey, clitext.CmdParamConfigSetKey, true).
			Param(paramValue, clitext.CmdParamConfigSetValue, true),
		contracts.Leaf(name("unset"), contracts.EffectAdmin, configUnsetRun(cliMessages, lang, path, edits)).Stewards(contracts.SessionAsks).Access(configResource).
			Param(paramKey, clitext.CmdParamConfigUnsetKey, true),
	)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func configGetRun(path func() string) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		doc, err := config.ReadDocument(path())
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(doc.Get(firstOf(input.Get(paramKey), input.Rest)))
	}
}

func configSetRun(cliMessages *clitext.Messages, lang languageSource, path func() string, edits *editLock) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(editConfig(cliMessages, lang, path(), input.Get(paramKey), clitext.HostConfigSet, edits, func(doc *config.Document, key string) error {
			return doc.Set(key, input.Get(paramValue))
		}))
	}
}

func configUnsetRun(cliMessages *clitext.Messages, lang languageSource, path func() string, edits *editLock) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(editConfig(cliMessages, lang, path(), input.Get(paramKey), clitext.HostConfigUnset, edits, (*config.Document).Unset))
	}
}

func editConfig(cliMessages *clitext.Messages, lang languageSource, path, rawKey string, done clitext.Key, edits *editLock, edit func(*config.Document, string) error) (string, error) {
	key := strings.TrimSpace(rawKey)
	release := edits.hold(path)
	defer release()
	doc, err := config.ReadDocument(path)
	if err != nil {
		return "", err
	}
	if editErr := edit(&doc, key); editErr != nil {
		return "", editErr
	}
	backup, err := doc.Write(path)
	if err != nil {
		return "", err
	}
	text := replyText(cliMessages, lang())
	out := text.Text(done, clitext.Params{clitext.ParamKey: key, clitext.ParamPath: path})
	if backup != "" {
		out += "\n" + text.Text(clitext.HostConfigBackup, clitext.Params{clitext.ParamPath: backup})
	}
	return out, nil
}
