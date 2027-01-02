package host

import (
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/startupsecret"
)

func wiredBridges(needs supervisor.Needs, layout RuntimeLayout, store *state.State, instID string, sessions *sessionTable) supervisor.Needs {
	needs.InstanceID = instID
	needs.CommandSocket = func(session string) string { return daemonlink.SessionCommandPath(layout, instID, session) }
	needs.SessionToken = sessions.tokens.Issue
	needs.Hosts = func(name string) (supervisor.Placement, bool) { return bridgePlacement(store, name) }
	needs.Ungated = ungatedBackend
	return needs
}

func bridgePlacement(store *state.State, name string) (supervisor.Placement, bool) {
	host, ok := store.FindHost(name)
	if !ok {
		return supervisor.Placement{}, false
	}
	return supervisor.Placement{SSH: host.SSH, Bin: host.Bin, HostKey: host.HostKey, KnownHosts: host.KnownHosts, BinSHA256: host.BinSHA256}, true
}

func operatorBridges(self string, options Options) supervisor.Needs {
	return supervisor.Needs{
		Bin:        self,
		Layout:     options.Runtime,
		SSHVersion: options.sshVersion,
		StatePath:  options.StatePath,
		BridgeEnv:  func(string) []string { return startupSecretEnv() },
		RemoteEnv:  remoteBridgeEnvNames(),
	}
}

func startupSecretEnv() []string {
	return append(startupsecret.Gateway.EnvPairs(), startupsecret.AnnounceKey.EnvPairs()...)
}
