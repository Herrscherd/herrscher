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
	"github.com/Herrscherd/herrscher/core/localized"
)

const forgeEventBuffer = 2

type forgeLink interface {
	status(ctx context.Context) (forgeAccount, error)
	name() string
	installURL() string
	connect(ctx context.Context, text func(key string, params map[string]any) string, show func(link, note string)) error
}

type forgeAccount struct {
	connected bool
	login     string
	source    contracts.TokenSource
	forgeErr  error
}

type liveForge struct {
	connections host.SignInConnections
	host        contracts.ForgeHost
}

func (link liveForge) name() string {
	if declared := forgeport.Declaration(); declared != nil && declared.Name != "" {
		return declared.Name
	}
	return link.connections.Family()
}

func (link liveForge) installURL() string {
	return link.connections.Pages().Install
}

func (link liveForge) status(ctx context.Context) (forgeAccount, error) {
	connections, err := link.connections.Connections(ctx)
	if err != nil {
		return forgeAccount{}, err
	}
	connection, found := connectionOf(connections, link.host)
	if !found {
		return forgeAccount{}, nil
	}
	token, err := connection.Credentials.Token(ctx, link.host)
	if errors.Is(err, contracts.ErrForgeNotConnected) {
		return forgeAccount{}, nil
	}
	if err != nil {
		return forgeAccount{}, err
	}
	status := forgeAccount{connected: true, source: token.Source()}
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

func (link liveForge) forgeLogin(ctx context.Context, creds contracts.ForgeCredentials) (string, error) {
	forge, err := forgeport.Open(ctx, forgeport.Family(), link.host, creds)
	if err != nil {
		return "", err
	}
	connection, err := forge.Connection(ctx)
	if err != nil {
		return "", err
	}
	return connection.Login, nil
}

func (link liveForge) connect(ctx context.Context, text func(key string, params map[string]any) string, show func(link, note string)) error {
	run := contracts.SignInRun{Link: show, Text: text}
	return link.connections.Connect(ctx, link.host, nil, run)
}

type forgeState struct {
	status    forgeAccount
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

type forgeStatusMsg struct {
	status forgeAccount
	err    error
}

type forgeNoteMsg struct {
	flow   uint64
	note   string
	events <-chan tea.Msg
}

type forgeConnectDoneMsg struct {
	flow uint64
	err  error
}

func (model *setupModel) forgeStatus() tea.Cmd {
	link := model.deps.forge
	if link == nil || model.forge.busy {
		return nil
	}
	model.forge.busy = true
	parent := model.ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, probeTimeout)
		defer cancel()
		status, err := link.status(ctx)
		return forgeStatusMsg{status: status, err: err}
	}
}

func (model *setupModel) connectForge() tea.Cmd {
	link := model.deps.forge
	if link == nil || model.forge.busy {
		return nil
	}
	ctx, cancel := context.WithCancel(model.ctx)
	model.forge.flow++
	flow := model.forge.flow
	model.forge.cancel = cancel
	model.forge.busy = true
	model.forge.failure = nil
	finished := make(chan struct{})
	model.forge.finished = finished
	events := make(chan tea.Msg, forgeEventBuffer)
	messages := model.messages
	text := func(key string, params map[string]any) string {
		return msg(messages, clitext.ExternalKey(key), params)
	}
	go func() {
		defer close(finished)
		err := link.connect(ctx, text, func(_, note string) {
			sendForge(ctx, events, forgeNoteMsg{flow: flow, note: note, events: events})
		})
		events <- forgeConnectDoneMsg{flow: flow, err: err}
	}()
	return nextForgeEvent(events)
}

func sendForge(ctx context.Context, events chan<- tea.Msg, message tea.Msg) {
	select {
	case events <- message:
	case <-ctx.Done():
	}
}

func nextForgeEvent(events <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg { return <-events }
}

func (model *setupModel) cancelForge() {
	if model.forge.cancel != nil {
		model.forge.cancel()
		model.forge.cancel = nil
	}
}

func (model *setupModel) stopForge() {
	model.forge.flow++
	model.cancelForge()
	model.forge.busy = false
	model.forge.awaiting = false
	model.forge.note = ""
	model.forge.failure = nil
}

func (model *setupModel) joinForge() {
	if model.forge.finished == nil {
		return
	}
	select {
	case <-model.forge.finished:
		model.forge.finished = nil
	case <-time.After(model.deps.abandonWait):
	}
}

func (model *setupModel) leaveScreen(next setupScreen) {
	if model.screen == screenConnections && next != screenConnections {
		model.stopForge()
	}
}

func (model *setupModel) forgeStatusDone(done forgeStatusMsg) {
	model.forge.busy = false
	model.forge.known = done.err == nil
	model.forge.statusErr = done.err
	model.forge.status = done.status
}

func (model *setupModel) forgeNoteShown(shown forgeNoteMsg) tea.Cmd {
	if shown.flow != model.forge.flow {
		return nextForgeEvent(shown.events)
	}
	model.forge.awaiting = true
	model.forge.note = shown.note
	return nextForgeEvent(shown.events)
}

func (model *setupModel) forgeConnectDone(done forgeConnectDoneMsg) tea.Cmd {
	if done.flow != model.forge.flow {
		return nil
	}
	model.cancelForge()
	model.forge.awaiting = false
	model.forge.busy = false
	model.forge.failure = done.err
	if done.err != nil {
		return nil
	}
	return model.forgeStatus()
}

func (model *setupModel) forgeName() clitext.Params {
	return clitext.Params{clitext.ParamName: model.deps.forge.name()}
}

func (model *setupModel) forgeRows() []setupRow {
	link := model.deps.forge
	if link == nil {
		return nil
	}
	rows := []setupRow{line(toneGroup, link.name()), model.forgeStateRow()}
	if model.forge.awaiting {
		rows = append(rows, line(toneInfo, "  "+model.forge.note))
	}
	if model.forge.failure != nil {
		rows = append(rows, line(toneBad, "  ✗ "+msgCaused(model.messages, clitext.SetupForgeFailed, nil, localized.CauseError(model.forge.failure.Error()))))
	}
	return append(rows, action(model.text(clitext.SetupForgeConnect, model.forgeName()), model.text(clitext.SetupForgeInstall, clitext.Params{clitext.ParamURL: link.installURL()}), func(target *setupModel) tea.Cmd { return target.connectForge() }))
}

func (model *setupModel) forgeStateRow() setupRow {
	state := model.forgeSection()
	return line(state.tone, "  "+state.text)
}

func (model *setupModel) forgeSection() sectionState {
	switch {
	case model.forge.busy && !model.forge.known:
		return sectionState{tone: toneDim, text: model.text(clitext.SetupProbeRunning, nil)}
	case model.forge.statusErr != nil:
		return sectionState{tone: toneBad, text: msgCaused(model.messages, clitext.SetupForgeStatusFailed, nil, localized.CauseError(model.forge.statusErr.Error()))}
	case !model.forge.known:
		return sectionState{tone: toneDim, text: model.text(clitext.SetupProbeRunning, nil)}
	case !model.forge.status.connected:
		return sectionState{tone: toneWarn, text: model.text(clitext.AccountStateDisconnected, nil)}
	case model.forge.status.forgeErr != nil:
		return model.forgeFailure(model.forge.status.forgeErr)
	}
	source := model.text(clitext.ForgeSourceKey(model.forge.status.source), nil)
	return sectionState{tone: toneOK, text: model.text(clitext.SetupForgeConnected, clitext.Params{clitext.ParamLogin: model.forgeLoginText(), clitext.ParamSource: source})}
}

func (model *setupModel) forgeLoginText() string {
	if login := model.forge.status.login; login != "" {
		return login
	}
	return model.text(clitext.ConnectLoginUnknown, nil)
}

func (model *setupModel) forgeFailure(err error) sectionState {
	var limited *contracts.ForgeRateLimitedError
	switch {
	case errors.Is(err, contracts.ErrForgeNotConnected):
		return sectionState{tone: toneWarn, text: model.text(clitext.AccountStateDisconnected, nil)}
	case errors.Is(err, contracts.ErrForgeUnauthorized):
		return sectionState{tone: toneBad, text: model.text(clitext.SetupForgeRefused, model.forgeName())}
	case errors.As(err, &limited):
		return sectionState{tone: toneWarn, text: model.text(clitext.SetupForgeLimited, model.forgeName())}
	}
	return sectionState{tone: toneBad, text: msgCaused(model.messages, clitext.SetupForgeUnreadable, clitext.Params{clitext.ParamName: model.deps.forge.name()}, err)}
}

func (model *setupModel) connectionRows() []setupRow {
	return append(
		model.forgeRows(),
		blank(),
		action(model.text(clitext.SetupConnectionsSkip, nil), "", func(target *setupModel) tea.Cmd { return target.back() }),
	)
}

func liveForgeLink() forgeLink {
	connections, err := host.TerminalSignIn(forgeport.Family())
	if err != nil {
		return nil
	}
	parsed, err := connections.DefaultHost()
	if err != nil {
		return nil
	}
	return liveForge{connections: connections, host: parsed}
}

func (model *setupModel) connectionsSection() hubSection {
	state := model.forgeSection()
	return hubSection{name: model.text(clitext.SetupSectionConnections, nil), state: state.text, screen: screenConnections, tone: state.tone}
}
