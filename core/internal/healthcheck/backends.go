package healthcheck

import (
	"context"
	"errors"
	"log/slog"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/health"
)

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
		probes = append(probes, health.Probe{Check: check, Run: s.backendRun(plugin, "", nil)})
		for _, account := range accounts {
			if account.Vendor == plugin.Manifest.Kind {
				probes = append(probes, s.accountProbe(plugin, check, account))
			}
		}
	}
	return probes
}

func (s *Suite) accountProbe(plugin contracts.Plugin, check health.Check, account Account) health.Probe {
	check.Account, check.Default = account.Name, account.Default
	env, err := declaration.ProfileEnv(account.Vendor, account.Dir)
	if err != nil {
		slog.Warn("health: profile env unavailable", "vendor", account.Vendor, "err", err)
		return health.Probe{Check: check, Run: reports(profileFailure(err))}
	}
	return health.Probe{Check: check, Run: s.backendRun(plugin, account.Name, env)}
}

func profileFailure(err error) contracts.ProbeReport {
	if errors.Is(err, contracts.ErrNoProfileHome) {
		return contracts.ProbeReport{State: contracts.HealthOff}
	}
	return health.Unreachable(err)
}

func (s *Suite) backendRun(plugin contracts.Plugin, account contracts.ProfileName, env map[string]string) probeRun {
	vendor := plugin.Manifest.Kind
	if plugin.Probe == nil {
		return func(ctx context.Context, _ bool) (contracts.ProbeReport, health.Measured) {
			return s.loginReport(ctx, vendor, account, env), health.Measured{}
		}
	}
	probe := func(ctx context.Context, access contracts.ProbeAccess) contracts.ProbeReport {
		return plugin.Probe(ctx, s.needs.Models(vendor, access))
	}
	return pluginRun(plugin.Manifest.Config, probe, account, envx.Over(env, os.Getenv))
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
