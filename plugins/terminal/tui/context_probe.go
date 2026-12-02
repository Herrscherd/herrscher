package tui

import (
	"encoding/json"

	tea "github.com/charmbracelet/bubbletea"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const verbContext = "context"

type contextProbeMsg struct {
	channel string
	out     string
	err     error
}

func (m *model) probeContextCmd() tea.Cmd {
	target := m.tabs[m.active]
	if target == nil || target.busy || target.injectedKnown {
		return nil
	}
	name := m.sessionName(target.channel)
	if name == "" {
		return nil
	}
	backend := m.tm
	channel := target.channel
	args := []string{sessionVerb, verbContext, argName, name}
	return func() tea.Msg {
		out, err := backend.Dispatch(args)
		return contextProbeMsg{channel: channel, out: out, err: err}
	}
}

func (m *model) handleContextProbe(msg contextProbeMsg) {
	target := m.tabs[msg.channel]
	if target == nil || target.injectedKnown || msg.err != nil {
		return
	}
	var sizes []contracts.InjectedPart
	if err := json.Unmarshal([]byte(msg.out), &sizes); err != nil {
		return
	}
	target.injected = sizes
	target.injectedKnown = true
}
