package manage

import (
	"context"
	"errors"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/host"
)

const gitHubEventBuffer = 2

type gitHubLink interface {
	status(ctx context.Context) (gitHubStatus, error)
	installURL() string
	connect(ctx context.Context, text func(key string, params map[string]any) string, show func(link, note string)) error
}

type gitHubStatus struct {
	connected bool
	login     string
	source    contracts.TokenSource
	forgeErr  error
}

type liveGitHub struct {
	connections host.SignInConnections
	host        contracts.ForgeHost
}

func (link liveGitHub) installURL() string {
	return link.connections.Pages().Install
}

func (link liveGitHub) status(ctx context.Context) (gitHubStatus, error) {
	connections, err := link.connections.Connections(ctx)
	if err != nil {
		return gitHubStatus{}, err
	}
	connection, found := connectionOf(connections, link.host)
	if !found {
		return gitHubStatus{}, nil
	}
	token, err := connection.Credentials.Token(ctx, link.host)
	if errors.Is(err, contracts.ErrForgeNotConnected) {
		return gitHubStatus{}, nil
	}
	if err != nil {
		return gitHubStatus{}, err
	}
	status := gitHubStatus{connected: true, source: token.Source()}
	status.login, status.forgeErr = link.forgeLogin(ctx, connection.Credentials)
	return status, nil
}

func connectionOf(connections []connectors.ForgeConnection, forgeHost contracts.ForgeHost) (connectors.ForgeConnection, bool) {
	for _, connection := range connections {
		if connection.Host == forgeHost {
			return connection, true
		}
	}
	return connectors.ForgeConnection{}, false
}

func (link liveGitHub) forgeLogin(ctx context.Context, creds contracts.ForgeCredentials) (string, error) {
	forge, err := forgeport.Open(ctx, forgeport.KindGitHub, link.host, creds)
	if err != nil {
		return "", err
	}
	connection, err := forge.Connection(ctx)
	if err != nil {
		return "", err
	}
	return connection.Login, nil
}

func (link liveGitHub) connect(ctx context.Context, text func(key string, params map[string]any) string, show func(link, note string)) error {
	run := contracts.SignInRun{Link: show, Text: text}
	return link.connections.Connect(ctx, link.host, nil, run)
}

type gitHubState struct {
	status    gitHubStatus
	statusErr error
	known     bool
	busy      bool
	awaiting  bool
	note      string
	failure   error
	flow      uint64
	cancel    context.CancelFunc
	finished  chan struct{}
}

type gitHubStatusMsg struct {
	status gitHubStatus
	err    error
}

type gitHubCodeMsg struct {
	flow   uint64
	note   string
	events <-chan tea.Msg
}

type gitHubConnectDoneMsg struct {
	flow uint64
	err  error
}

func (model *setupModel) githubStatus() tea.Cmd {
	link := model.deps.github
	if link == nil || model.github.busy {
		return nil
	}
	model.github.busy = true
	parent := model.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, probeTimeout)
		defer cancel()
		status, err := link.status(ctx)
		return gitHubStatusMsg{status: status, err: err}
	}
}

func (model *setupModel) connectGitHub() tea.Cmd {
	link := model.deps.github
	if link == nil || model.github.busy {
		return nil
	}
	ctx, cancel := context.WithCancel(model.ctx)
	model.github.flow++
	flow := model.github.flow
	model.github.cancel = cancel
	model.github.busy = true
	model.github.failure = nil
	finished := make(chan struct{})
	model.github.finished = finished
	events := make(chan tea.Msg, gitHubEventBuffer)
	messages := model.messages
	text := func(key string, params map[string]any) string {
		return msg(messages, clitext.Key(key), clitext.Params(params))
	}
	go func() {
		defer close(finished)
		err := link.connect(ctx, text, func(_, note string) {
			sendGitHub(ctx, events, gitHubCodeMsg{flow: flow, note: note, events: events})
		})
		events <- gitHubConnectDoneMsg{flow: flow, err: err}
	}()
	return nextGitHubEvent(events)
}

func sendGitHub(ctx context.Context, events chan<- tea.Msg, message tea.Msg) {
	select {
	case events <- message:
	case <-ctx.Done():
	}
}

func nextGitHubEvent(events <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg { return <-events }
}

func (model *setupModel) cancelGitHub() {
	if model.github.cancel != nil {
		model.github.cancel()
		model.github.cancel = nil
	}
}

func (model *setupModel) stopGitHub() {
	model.github.flow++
	model.cancelGitHub()
	model.github.busy = false
	model.github.awaiting = false
	model.github.note = ""
	model.github.failure = nil
}

func (model *setupModel) joinGitHub() {
	if model.github.finished == nil {
		return
	}
	select {
	case <-model.github.finished:
		model.github.finished = nil
	case <-time.After(model.deps.abandonWait):
	}
}

func (model *setupModel) leaveScreen(next setupScreen) {
	if model.screen == screenConnections && next != screenConnections {
		model.stopGitHub()
	}
}

func (model *setupModel) gitHubStatusDone(done gitHubStatusMsg) {
	model.github.busy = false
	model.github.known = done.err == nil
	model.github.statusErr = done.err
	model.github.status = done.status
}

func (model *setupModel) gitHubCodeShown(shown gitHubCodeMsg) tea.Cmd {
	if shown.flow != model.github.flow {
		return nextGitHubEvent(shown.events)
	}
	model.github.awaiting = true
	model.github.note = shown.note
	return nextGitHubEvent(shown.events)
}

func (model *setupModel) gitHubConnectDone(done gitHubConnectDoneMsg) tea.Cmd {
	if done.flow != model.github.flow {
		return nil
	}
	model.cancelGitHub()
	model.github.awaiting = false
	model.github.busy = false
	model.github.failure = done.err
	if done.err != nil {
		return nil
	}
	return model.githubStatus()
}

func (model *setupModel) installURL() string {
	if link := model.deps.github; link != nil {
		return link.installURL()
	}
	return ""
}

func (model *setupModel) githubRows() []setupRow {
	rows := []setupRow{line(toneGroup, model.text(clitext.SetupGitHubTitle, nil)), model.githubStateRow()}
	if model.github.awaiting {
		rows = append(rows, line(toneInfo, "  "+model.github.note))
	}
	if model.github.failure != nil {
		rows = append(rows, line(toneBad, "  ✗ "+model.text(clitext.SetupGitHubFailed, clitext.Params{clitext.ParamErr: model.github.failure.Error()})))
	}
	return append(rows, action(model.text(clitext.SetupGitHubConnect, nil), model.text(clitext.SetupGitHubInstall, clitext.Params{clitext.ParamURL: model.installURL()}), func(target *setupModel) tea.Cmd { return target.connectGitHub() }))
}

func (model *setupModel) githubStateRow() setupRow {
	state := model.githubState()
	return line(state.tone, "  "+state.text)
}

func (model *setupModel) githubState() sectionState {
	switch {
	case model.github.busy && !model.github.known:
		return sectionState{tone: toneDim, text: model.text(clitext.SetupProbeRunning, nil)}
	case model.github.statusErr != nil:
		return sectionState{tone: toneBad, text: model.text(clitext.SetupGitHubStatusFailed, clitext.Params{clitext.ParamErr: model.github.statusErr.Error()})}
	case !model.github.known:
		return sectionState{tone: toneDim, text: model.text(clitext.SetupProbeRunning, nil)}
	case !model.github.status.connected:
		return sectionState{tone: toneWarn, text: model.text(clitext.SetupGitHubNotConnected, nil)}
	case model.github.status.forgeErr != nil:
		return model.gitHubForgeState(model.github.status.forgeErr)
	}
	source := model.text(clitext.ForgeSourceKey(model.github.status.source), nil)
	return sectionState{tone: toneOK, text: model.text(clitext.SetupGitHubConnected, clitext.Params{clitext.ParamLogin: model.gitHubLogin(), clitext.ParamSource: source})}
}

func (model *setupModel) gitHubLogin() string {
	if login := model.github.status.login; login != "" {
		return login
	}
	return model.text(clitext.ConnectLoginUnknown, nil)
}

func (model *setupModel) gitHubForgeState(err error) sectionState {
	var limited *contracts.ForgeRateLimitedError
	switch {
	case errors.Is(err, contracts.ErrForgeNotConnected):
		return sectionState{tone: toneWarn, text: model.text(clitext.SetupGitHubNotConnected, nil)}
	case errors.Is(err, contracts.ErrForgeUnauthorized):
		return sectionState{tone: toneBad, text: model.text(clitext.SetupGitHubForgeRefused, nil)}
	case errors.As(err, &limited):
		return sectionState{tone: toneWarn, text: model.text(clitext.SetupGitHubForgeLimited, nil)}
	}
	return sectionState{tone: toneBad, text: model.text(clitext.SetupGitHubForgeFailed, clitext.Params{clitext.ParamErr: err.Error()})}
}

func (model *setupModel) connectionRows() []setupRow {
	return append(model.githubRows(),
		blank(),
		action(model.text(clitext.SetupConnectionsSkip, nil), "", func(target *setupModel) tea.Cmd { return target.back() }),
	)
}

func liveGitHubLink() gitHubLink {
	connections, err := host.TerminalSignIn(forgeport.KindGitHub)
	if err != nil {
		return nil
	}
	parsed, err := contracts.ParseForgeHost(forgeport.GitHubHost)
	if err != nil {
		return nil
	}
	return liveGitHub{connections: connections, host: parsed}
}

func (model *setupModel) connectionsSection() hubSection {
	state := model.githubState()
	return hubSection{name: model.text(clitext.SetupSectionConnections, nil), state: state.text, screen: screenConnections, tone: state.tone}
}
