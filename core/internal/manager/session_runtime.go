package manager

import (
	"context"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type runtimeChoice struct {
	cmd      string
	explicit bool
	backend  string
	agent    string
	vendor   string
	model    string
}

// AccountCheckTimeout bounds the account check a session start runs on a remote host.
const AccountCheckTimeout = 30 * time.Second

func (h *Handler) checkSessionAccount(ctx context.Context, input contracts.Input, runtime runtimeChoice) (string, string, error) {
	explicitAccount, _ := input.Lookup("account")
	hostName, err := h.resolveCreateHost(input, runtime.agent)
	if err != nil {
		return "", "", err
	}
	account := chooseSessionAccount(explicitAccount, h.agentAccount(runtime.agent))
	err = h.checkAccountUsable(ctx, hostName, runtime, account)
	if err != nil {
		if account != explicitAccount {
			err = h.causedBy(clitext.HostErrAccountOfAgent, clitext.Params{clitext.ParamAgent: runtime.agent}, err)
		}
		return "", "", err
	}
	return hostName, account, nil
}

// PreflightAccount reports the project, host or account refusal that a session create of this caller would meet, without creating anything.
func (h *Handler) PreflightAccount(ctx context.Context, input contracts.Input) error {
	if err := h.checkProjectWriter(ctx, input); err != nil {
		return err
	}
	runtime, err := h.chooseRuntime(input)
	if err != nil {
		return err
	}
	_, _, err = h.checkSessionAccount(ctx, input, runtime)
	return err
}

func (h *Handler) chooseRuntime(input contracts.Input) (runtimeChoice, error) {
	var runtime runtimeChoice
	runtime.cmd = h.defaultCmd
	if c, ok := input.Lookup("cmd"); ok && c != "" {
		runtime.cmd = c
		runtime.explicit = true
	}
	runtime.backend, _ = input.Lookup("backend")
	if runtime.backend == "" {
		runtime.backend = "stream"
	}
	runtime.agent, _ = input.Lookup("agent")
	noAgent := input.Bool("no-agent")
	if noAgent && runtime.agent != "" {
		return runtimeChoice{}, h.failure(clitext.HostErrConflictingAgent, nil, ErrConflictingAgent)
	}
	if runtime.agent == "" && !noAgent {
		runtime.agent = h.defaultAgent()
	}
	runtime.vendor, _ = input.Lookup("vendor")
	model, _ := input.Lookup("model")
	agentModel, agentBackend := h.agentDefaults(runtime.agent)
	fallbackVendor := runtime.vendor
	if fallbackVendor == "" {
		fallbackVendor = agentBackend
	}
	runtime.model = h.resolveModel(model, fallbackVendor, agentModel, runtime.explicit)
	if err := h.checkModel(runtime.vendor, runtime.model); err != nil {
		return runtimeChoice{}, err
	}
	if err := h.checkEffectiveBackend(h.vendorOf(runtime), runtime.cmd, runtime.model); err != nil {
		return runtimeChoice{}, err
	}
	effort, _ := input.Lookup("effort")
	if err := h.checkEffort(runtime.cmd, runtime.model, effort); err != nil {
		return runtimeChoice{}, err
	}
	runtime.cmd = withEffort(runtime.cmd, effort)
	if err := h.checkSpawnSource(runtime.explicit, runtime.model); err != nil {
		return runtimeChoice{}, err
	}
	return runtime, nil
}

func withEffort(cmd, effort string) string {
	if effort == "" {
		return cmd
	}
	return strings.TrimSpace(cmd) + " --effort " + effort
}

func (h *Handler) vendorOf(runtime runtimeChoice) string {
	if runtime.vendor != "" {
		return runtime.vendor
	}
	if agentSpec, found := h.agents.Get(runtime.agent); found {
		return agentSpec.Backend
	}
	return ""
}

func chooseSessionAccount(explicit, agentAccount string) string {
	if explicit != "" {
		return explicit
	}
	return agentAccount
}

func (h *Handler) agentAccount(agentName string) string {
	if agentName == "" {
		return ""
	}
	if a, ok := h.agents.Get(agentName); ok {
		return a.Account
	}
	return ""
}

func (h *Handler) requestedHost(input contracts.Input, agentName string) string {
	hostName, _ := input.Lookup("host")
	hostName = strings.TrimSpace(hostName)
	if hostName == "" && agentName != "" {
		if a, ok := h.agents.Get(agentName); ok {
			hostName = a.Host
		}
	}
	return hostName
}

func normalizeHost(hostName string) string {
	if hostName == fleet.Local {
		return ""
	}
	return hostName
}

func (h *Handler) checkHostReady(ctx context.Context, hostName string) (*state.HostSlot, error) {
	if hostName == "" || h.hs == nil {
		return state.NoHostSlot(), nil
	}
	return h.hs.Ready(ctx, hostName)
}

func (h *Handler) checkHostReadyForSession(ctx context.Context, hostName, session, project string) (*state.HostSlot, error) {
	if hostName == "" || h.hs == nil {
		return state.NoHostSlot(), nil
	}
	return h.hs.ReadyForSession(ctx, hostName, session, project)
}
