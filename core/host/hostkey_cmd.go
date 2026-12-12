package host

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	bytesPerGiB = 1 << 30

	paramHostKey      = "host-key"
	paramAllowProject = "allow-project"
	paramAllowAll     = "allow-all-projects"
	paramMaxSessions  = "max-sessions"
	paramWhenFull     = "when-full"
	sha256Prefix      = "SHA256:"
)

func hostTrustVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New("host", "trust").
		Help(clitext.CmdHelpHostTrust).
		ValueParam(paramName, clitext.CmdParamHostTrustName, false).
		ValueParam(paramHostKey, clitext.CmdParamHostTrustKey, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(trustHost(ctx, messages, cliMessages, lang, store, input))
		})
}

func hostSetVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New("host", "set").
		Help(clitext.CmdHelpHostSet).
		ValueParam(paramName, clitext.CmdParamHostSetName, false).
		ValueParam(paramAllowProject, clitext.CmdParamHostSetProjects, false).
		Param(paramAllowAll, clitext.CmdParamHostSetAllowAll, false).
		ValueParam(paramMaxSessions, clitext.CmdParamHostSetMax, false).
		ValueParam(paramWhenFull, clitext.CmdParamHostSetWhenFull, false).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(setHost(cliMessages, lang, store, input))
		})
}

func trustHost(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, input contracts.Input) (string, error) {
	name := targetHostName(store, input)
	host, ok := store.FindHost(name)
	if !ok {
		return "", unknownHost(store, name, "trust")
	}
	key, err := runner.ScanHostKey(ctx, host.SSH, messages.sshVersion)
	if err != nil {
		return "", err
	}
	given := strings.TrimSpace(input.Get(paramHostKey))
	if given == "" {
		return presentedKey(cliMessages, lang(), name, key), nil
	}
	if checkErr := checkGivenKey(given, key); checkErr != nil {
		return "", checkErr
	}
	knownHosts := store.KnownHostsFile(name)
	staged, err := runner.StagePinHostKey(knownHosts, key)
	if err != nil {
		return "", err
	}
	defer runner.DiscardPin(staged)
	if _, updateErr := store.UpdateHost(name, pinKey(key.Fingerprint, knownHosts)); updateErr != nil {
		return "", hostLookupError(store, name, "trust", updateErr)
	}
	if commitErr := runner.CommitPin(staged, knownHosts); commitErr != nil {
		if _, restoreErr := store.UpdateHost(name, restorePin(host)); restoreErr != nil {
			return "", errors.Join(commitErr, restoreErr)
		}
		return "", commitErr
	}
	return cliMessages.Text(lang(), clitext.HostKeyTrusted, clitext.Params{clitext.ParamHost: name, clitext.ParamFingerprint: key.Fingerprint})
}

func pinKey(fingerprint, knownHosts string) func(*state.Host) error {
	return func(host *state.Host) error {
		host.HostKey, host.KnownHosts, host.KeyChanged = fingerprint, knownHosts, ""
		return nil
	}
}

func restorePin(previous state.Host) func(*state.Host) error {
	return func(host *state.Host) error {
		host.HostKey, host.KnownHosts, host.KeyChanged = previous.HostKey, previous.KnownHosts, previous.KeyChanged
		return nil
	}
}

func checkGivenKey(given string, key runner.HostKey) error {
	if !strings.HasPrefix(given, sha256Prefix) {
		return errHostKeyFormat
	}
	if given != key.Fingerprint {
		return errHostKeyMismatch
	}
	return nil
}

func hostLookupError(store *state.State, name, verb string, err error) error {
	if errors.Is(err, state.ErrUnknownHost) {
		return unknownHost(store, name, verb)
	}
	return err
}

func setHost(cliMessages *clitext.Messages, lang languageSource, store *state.State, input contracts.Input) (string, error) {
	name := targetHostName(store, input)
	if _, ok := store.FindHost(name); !ok {
		return "", unknownHost(store, name, "set")
	}
	if !settingsRequested(input) {
		return "", errSetNothing
	}
	if _, err := store.UpdateHost(name, func(host *state.Host) error { return applySettings(host, input) }); err != nil {
		return "", hostLookupError(store, name, "set", err)
	}
	return cliMessages.Text(lang(), clitext.HostSetDone, clitext.Params{clitext.ParamHost: name})
}

func presentedKey(cliMessages *clitext.Messages, lang i18n.Language, name string, key runner.HostKey) string {
	text, err := cliMessages.Text(lang, clitext.HostKeyPresented, clitext.Params{clitext.ParamHost: name, clitext.ParamFingerprint: key.Fingerprint})
	if err != nil {
		return err.Error()
	}
	return text
}

func settingsRequested(input contracts.Input) bool {
	for _, name := range []string{paramAllowProject, paramMaxSessions, paramWhenFull} {
		if _, ok := input.Lookup(name); ok {
			return true
		}
	}
	return input.Bool(paramAllowAll)
}

func applySettings(host *state.Host, input contracts.Input) error {
	projects, hasProjects := input.Lookup(paramAllowProject)
	allProjects := input.Bool(paramAllowAll)
	if hasProjects && allProjects {
		return errSetConflict
	}
	if hasProjects {
		list, err := parseProjects(projects)
		if err != nil {
			return err
		}
		host.Projects, host.AllProjects = list, false
	}
	if allProjects {
		host.Projects, host.AllProjects = nil, true
	}
	if raw, ok := input.Lookup(paramMaxSessions); ok {
		limit, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || limit < 0 {
			return errMaxSessionsInvalid
		}
		host.MaxSessions = limit
	}
	if raw, ok := input.Lookup(paramWhenFull); ok {
		policy, err := state.ParseFullPolicy(strings.TrimSpace(raw))
		if err != nil {
			return err
		}
		host.WhenFull = policy
	}
	return nil
}

var projectNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

func parseProjects(raw string) ([]string, error) {
	var projects []string
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if !projectNamePattern.MatchString(name) {
			return nil, withDetail(errProjectName, fmt.Sprintf("%q", name))
		}
		projects = append(projects, name)
	}
	if len(projects) == 0 {
		return nil, errProjectsEmpty
	}
	return projects, nil
}

func projectsDeclared(input contracts.Input) bool {
	_, hasProjects := input.Lookup(paramAllowProject)
	return hasProjects || input.Bool(paramAllowAll)
}

func hostKeyStateKey(host state.Host) clitext.Key {
	switch {
	case host.KeyChanged != "":
		return clitext.HostKeyStateBlocked
	case host.HostKey == "":
		return clitext.HostKeyStateNotPinned
	default:
		return clitext.HostKeyStatePinned
	}
}

func hostKeyLine(cliMessages *clitext.Messages, lang i18n.Language, host state.Host, running int) string {
	keyState, err := cliMessages.Text(lang, hostKeyStateKey(host), nil)
	if err != nil {
		return err.Error()
	}
	sessions, err := sessionsText(cliMessages, lang, host, running)
	if err != nil {
		return err.Error()
	}
	load, err := loadText(cliMessages, lang, host)
	if err != nil {
		return err.Error()
	}
	text, err := cliMessages.Text(lang, clitext.HostListDetail, clitext.Params{clitext.ParamKey: keyState, clitext.ParamSessions: sessions, clitext.ParamLoad: load})
	if err != nil {
		return err.Error()
	}
	return text
}

func sessionsText(cliMessages *clitext.Messages, lang i18n.Language, host state.Host, running int) (string, error) {
	maxText := strconv.Itoa(host.MaxSessions)
	if host.MaxSessions == 0 {
		text, err := cliMessages.Text(lang, clitext.HostSessionsUnlimited, nil)
		if err != nil {
			return "", err
		}
		maxText = text
	}
	return cliMessages.Text(lang, clitext.HostSessionsLine, clitext.Params{clitext.ParamSessions: running, clitext.ParamMax: maxText})
}

func resourcesText(cliMessages *clitext.Messages, lang i18n.Language, cores int, memoryBytes uint64) string {
	if cores == 0 {
		return textOrError(cliMessages.Text(lang, clitext.HostResourcesUnknown, nil))
	}
	params := clitext.Params{clitext.ParamCores: strconv.Itoa(cores), clitext.ParamMemory: fmt.Sprintf("%.1f", float64(memoryBytes)/bytesPerGiB)}
	return textOrError(cliMessages.Text(lang, clitext.HostResourcesLine, params))
}

func loadText(cliMessages *clitext.Messages, lang i18n.Language, host state.Host) (string, error) {
	if host.Load == nil {
		return cliMessages.Text(lang, clitext.HostLoadUnknown, nil)
	}
	return cliMessages.Text(lang, clitext.HostLoadLine, clitext.Params{clitext.ParamLoad: fmt.Sprintf("%.2f", *host.Load)})
}
