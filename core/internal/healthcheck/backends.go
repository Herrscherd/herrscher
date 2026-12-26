package healthcheck

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/health"
)

const commandKey = "cmd"

func (s *Suite) backendProbes() []health.Probe {
	accounts, err := s.needs.Accounts.List()
	if err != nil {
		slog.Warn("health: account profiles unreadable", "err", err)
	}
	var probes []health.Probe
	backends := contracts.Default.Backends()
	for index := range backends {
		plugin := backends[index]
		check := identified(health.Check{Group: health.GroupBackends, Name: plugin.Manifest.Kind}, plugin.Manifest)
		probes = append(probes, health.Probe{Check: check, Run: s.backendRun(plugin, "", !hasDefault(accounts, plugin.Manifest.Kind), nil)})
		for _, account := range accounts {
			if account.Vendor == plugin.Manifest.Kind {
				probes = append(probes, s.accountProbe(plugin, check, account))
			}
		}
	}
	return probes
}

func hasDefault(accounts []Account, vendor string) bool {
	return slices.ContainsFunc(accounts, func(account Account) bool { return account.Default && account.Vendor == vendor })
}

func (s *Suite) accountProbe(plugin contracts.Plugin, check health.Check, account Account) health.Probe {
	check.Account, check.Default = account.Name, account.Default
	env, err := declaration.ProfileEnv(account.Vendor, account.Dir)
	if err != nil {
		slog.Warn("health: profile env unavailable", "vendor", account.Vendor, "err", err)
		return health.Probe{Check: check, Run: reports(profileFailure(err))}
	}
	return health.Probe{Check: check, Run: s.backendRun(plugin, account.Name, account.Default, env)}
}

func profileFailure(err error) contracts.ProbeReport {
	if errors.Is(err, contracts.ErrNoProfileHome) {
		return contracts.ProbeReport{State: contracts.HealthOff}
	}
	return health.Unreachable(err)
}

func (s *Suite) backendRun(plugin contracts.Plugin, account contracts.ProfileName, isDefault bool, env map[string]string) probeRun {
	getenv := envx.Over(env, os.Getenv)
	run := s.backendReport(plugin, account, env, getenv)
	return func(ctx context.Context, deep bool) (contracts.ProbeReport, health.Measured) {
		report, measured := run(ctx, deep)
		measured.Backend = s.backendFacts(plugin, report, getenv)
		measured.Backend.WaitingSession = s.waitingSession(plugin.Manifest.Kind, report, account, isDefault)
		return report, measured
	}
}

func (s *Suite) waitingSession(vendor string, report contracts.ProbeReport, account contracts.ProfileName, isDefault bool) *health.WaitingSession {
	if s.needs.WaitingSession == nil || !signInRefused(report) {
		return nil
	}
	return s.needs.WaitingSession(vendor, account, isDefault)
}

func signInRefused(report contracts.ProbeReport) bool {
	return report.Detail.Code == contracts.CodeHealthNotLoggedIn || report.Detail.Code == contracts.CodeHealthCredentialsRefused
}

func (s *Suite) backendReport(plugin contracts.Plugin, account contracts.ProfileName, env map[string]string, getenv func(string) string) probeRun {
	vendor := plugin.Manifest.Kind
	if plugin.Probe == nil {
		return func(ctx context.Context, _ bool) (contracts.ProbeReport, health.Measured) {
			return s.loginReport(ctx, vendor, account, env), health.Measured{}
		}
	}
	probe := func(ctx context.Context, access contracts.ProbeAccess) contracts.ProbeReport {
		return plugin.Probe(ctx, s.needs.Models(vendor, access))
	}
	return pluginRun(plugin.Manifest.Config, probe, account, getenv)
}

func (s *Suite) backendFacts(plugin contracts.Plugin, report contracts.ProbeReport, getenv func(string) string) *health.Backend {
	backend := &health.Backend{CLI: cliFacts(plugin.Manifest.Config, getenv), Login: loginOf(report)}
	if backend.CLI != nil {
		backend.CLI.Version = report.Version
		backend.CLI.Install = installOf(plugin.Declaration)
	}
	if s.needs.BackendEnabled != nil {
		enabled, err := s.needs.BackendEnabled(plugin.Manifest.Kind)
		if err != nil {
			slog.Warn("health: backend configuration unreadable", "vendor", plugin.Manifest.Kind, "err", err)
		} else {
			backend.Enabled = &enabled
		}
	}
	return backend
}

func installOf(declared *contracts.BackendDeclaration) []string {
	if declared == nil {
		return nil
	}
	return slices.Clone(declared.Install)
}

func cliFacts(settings []contracts.Setting, getenv func(string) string) *health.CLI {
	setting, found := commandSetting(settings)
	if !found {
		return nil
	}
	fields := strings.Fields(setting.Default)
	origin := health.CLIFromDefault
	if setting.Env != "" && getenv(setting.Env) != "" {
		fields = strings.Fields(getenv(setting.Env))
		origin = health.CLIFromEnv
	}
	if len(fields) == 0 {
		return nil
	}
	cli := &health.CLI{Command: fields[0], Origin: origin}
	if path, err := exec.LookPath(cli.Command); err == nil {
		cli.Path = path
		cli.Channel = channelOf(resolvedPath(path))
	}
	return cli
}

func resolvedPath(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return path
	}
	return resolved
}

func channelOf(path string) string {
	segments := strings.Split(filepath.ToSlash(path), "/")
	switch {
	case slices.Contains(segments, "node_modules"):
		return health.ChannelNPM
	case slices.Contains(segments, "Cellar"), slices.Contains(segments, "homebrew"):
		return health.ChannelHomebrew
	}
	return ""
}

func commandSetting(settings []contracts.Setting) (contracts.Setting, bool) {
	for idx := range settings {
		if settings[idx].Key == commandKey {
			return settings[idx], true
		}
	}
	return contracts.Setting{}, false
}

func loginOf(report contracts.ProbeReport) health.Login {
	if report.Detail.Code == contracts.CodeHealthConnected {
		return health.LoginConnected
	}
	if report.Detail.Code == contracts.CodeHealthNotLoggedIn {
		return health.LoginSignedOut
	}
	return ""
}

func (s *Suite) loginReport(ctx context.Context, vendor string, account contracts.ProfileName, env map[string]string) contracts.ProbeReport {
	login, err := s.needs.Accounts.Login(ctx, vendor, env)
	if err != nil {
		return profileFailure(err)
	}
	switch login {
	case LoggedIn:
		return contracts.ProbeReport{State: contracts.HealthOK, Detail: contracts.Notice{Code: contracts.CodeHealthConnected}}
	case LoggedOut:
		return contracts.ProbeReport{
			State:  contracts.HealthOff,
			Detail: contracts.Notice{Code: contracts.CodeHealthNotLoggedIn},
			Remedy: s.loginRemedy(ctx, vendor, account),
		}
	case LoginUnknown:
	}
	return contracts.ProbeReport{State: contracts.HealthUnknown}
}

func (s *Suite) loginRemedy(ctx context.Context, vendor string, account contracts.ProfileName) contracts.Notice {
	command, err := s.needs.Accounts.SignInCommand(ctx, vendor, account)
	if err != nil {
		return contracts.Notice{}
	}
	return contracts.Notice{Code: contracts.CodeHealthRemedyRun, Args: []contracts.Arg{contracts.Text("Command", command)}}
}
