package manager

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func (h *Handler) planAccount(ctx context.Context, input contracts.Input, runtime launch.Runtime) (string, string, error) {
	hostName, err := h.resolveCreateHost(input, runtime.Agent)
	if err != nil {
		return "", "", err
	}
	account, err := h.launch.PlanAccount(ctx, runtime, hostName, input.Get("account"))
	if err != nil {
		return "", "", err
	}
	return hostName, account, nil
}

// PreflightAccount reports the project, host or account refusal that a session create of this caller would meet, without creating anything.
func (h *Handler) PreflightAccount(ctx context.Context, input contracts.Input) error {
	if err := h.checkProjectWriter(ctx, input); err != nil {
		return err
	}
	runtime, err := h.launch.Choose(ctx, launchWish(input))
	if err != nil {
		return err
	}
	_, _, err = h.planAccount(ctx, input, runtime)
	return err
}

func launchWish(input contracts.Input) launch.Wish {
	return launch.Wish{
		Cmd:     input.Get("cmd"),
		Backend: input.Get("backend"),
		Agent:   input.Get("agent"),
		NoAgent: input.Bool("no-agent"),
		Vendor:  input.Get("vendor"),
		Model:   input.Get("model"),
		Effort:  input.Get("effort"),
	}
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

func sessionRuntime(sess state.Session) launch.Runtime {
	return launch.Runtime{Cmd: sess.Cmd, Backend: sess.Backend, Agent: sess.Agent, Vendor: sess.Vendor, Model: sess.ModelID}
}
