package manage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	fakeForgeName    = "Forge"
	fakeForgeLink    = "https://forge.example/login/device"
	fakeForgeInstall = "https://forge.example/app"
	fakeForgeNote    = "To connect forge.example, open https://forge.example/login/device and enter the code ABCD-1234."
)

type fakeForge struct {
	connected  bool
	login      string
	account    string
	saves      int
	statusErr  error
	connectErr error
	forgeErr   error
	link       string
	note       string
	connects   int
	block      bool
	stubborn   chan struct{}
	entered    chan struct{}
	returned   chan struct{}
	cancelled  error
}

func (fake *fakeForge) installURL() string {
	return fakeForgeInstall
}

func (fake *fakeForge) status(context.Context) (forgeAccount, error) {
	return forgeAccount{connected: fake.connected, login: fake.login, source: contracts.TokenSourceSaved, forgeErr: fake.forgeErr}, fake.statusErr
}

func (fake *fakeForge) connect(ctx context.Context, _ func(key string, params map[string]any) string, show func(link, note string)) error {
	fake.connects++
	if fake.stubborn != nil {
		close(fake.entered)
		<-fake.stubborn
		close(fake.returned)
		return ctx.Err()
	}
	if fake.block {
		close(fake.entered)
		<-ctx.Done()
		fake.cancelled = ctx.Err()
		close(fake.returned)
		return ctx.Err()
	}
	show(fake.link, fake.note)
	if fake.connectErr != nil {
		return fake.connectErr
	}
	fake.connected, fake.login = true, fake.account
	fake.saves++
	return nil
}

func (*fakeForge) name() string { return fakeForgeName }

func forgeParams() clitext.Params { return clitext.Params{clitext.ParamName: fakeForgeName} }

func rowsText(model *setupModel) string {
	var parts []string
	for _, row := range model.rows() {
		parts = append(parts, row.text, row.hint)
	}
	return strings.Join(parts, "\n")
}

func connectedText() string {
	source := msg(testMessages(), clitext.ForgeSourceKey(contracts.TokenSourceSaved), nil)
	return msg(testMessages(), clitext.SetupForgeConnected, clitext.Params{clitext.ParamLogin: "octo", clitext.ParamSource: source})
}

func TestConnectionsShowTheConnectedForgeAccount(t *testing.T) {
	harness := newHarnessWithForge(t, nil, screenConnections, nil, &fakeForge{connected: true, login: "octo"})
	if text := rowsText(harness.model); !strings.Contains(text, connectedText()) {
		t.Fatalf("connections = %q, want %q", text, connectedText())
	}
}

func TestConnectionsSayWhenForgeIsNotConnected(t *testing.T) {
	harness := newHarnessWithForge(t, nil, screenConnections, nil, &fakeForge{})
	want := harness.text(clitext.SetupForgeNotConnected)
	if text := rowsText(harness.model); !strings.Contains(text, want) {
		t.Fatalf("connections = %q, want %q", text, want)
	}
}

func TestConnectionsReportAFailedStatusCheck(t *testing.T) {
	harness := newHarnessWithForge(t, nil, screenConnections, nil, &fakeForge{statusErr: errors.New("keyring locked")})
	want := msg(testMessages(), clitext.SetupForgeStatusFailed, clitext.Params{clitext.ParamErr: "keyring locked"})
	if text := rowsText(harness.model); !strings.Contains(text, want) {
		t.Fatalf("connections = %q, want %q", text, want)
	}
}

func TestConnectionsSayWhyTheForgeCannotNameTheAccount(t *testing.T) {
	cases := []struct {
		name   string
		cause  error
		key    clitext.Key
		params clitext.Params
	}{
		{"refused credential", contracts.ErrForgeUnauthorized, clitext.SetupForgeRefused, forgeParams()},
		{"rate limited", &contracts.ForgeRateLimitedError{}, clitext.SetupForgeLimited, forgeParams()},
		{"not connected at the forge", contracts.ErrForgeNotConnected, clitext.SetupForgeNotConnected, nil},
		{"other failure", errors.New("dial tcp: refused"), clitext.SetupForgeUnreadable, clitext.Params{clitext.ParamName: fakeForgeName, clitext.ParamErr: "dial tcp: refused"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			harness := newHarnessWithForge(t, nil, screenConnections, nil, &fakeForge{connected: true, forgeErr: tc.cause})
			text := rowsText(harness.model)
			if want := msg(testMessages(), tc.key, tc.params); !strings.Contains(text, want) {
				t.Fatalf("connections = %q, want %q", text, want)
			}
			if unknown := msg(testMessages(), clitext.ConnectLoginUnknown, nil); strings.Contains(text, unknown) {
				t.Fatalf("connections = %q, want no unknown login when the forge failed", text)
			}
		})
	}
}

func TestConnectionsSkipLeavesEverythingUnchanged(t *testing.T) {
	fake := &fakeForge{}
	harness := newHarnessWithForge(t, nil, screenConnections, nil, fake)
	harness.choose(t, harness.text(clitext.SetupConnectionsSkip))
	harness.expectScreen(t, screenHub)
	if fake.connects != 0 {
		t.Fatalf("skip started %d sign-in(s)", fake.connects)
	}
	if written := harness.model.draft.written(); len(written) != 0 {
		t.Fatalf("skip wrote settings: %v", written)
	}
}

func TestForgeConnectSavesTheAccountOnSuccess(t *testing.T) {
	fake := &fakeForge{account: "octo", link: fakeForgeLink, note: fakeForgeNote}
	harness := newHarnessWithForge(t, nil, screenConnections, nil, fake)
	harness.choose(t, msg(testMessages(), clitext.SetupForgeConnect, forgeParams()))
	if fake.connects != 1 {
		t.Fatalf("connects = %d, want 1", fake.connects)
	}
	if fake.saves != 1 || !fake.connected || fake.login != "octo" {
		t.Fatalf("store = saves %d connected %v login %q, want one save of octo", fake.saves, fake.connected, fake.login)
	}
	if text := rowsText(harness.model); !strings.Contains(text, connectedText()) {
		t.Fatalf("connections after sign-in = %q, want %q", text, connectedText())
	}
	if harness.model.forge.awaiting || harness.model.forge.failure != nil {
		t.Fatalf("forge = %+v, want no pending code and no failure", harness.model.forge)
	}
}

func TestForgeConnectFailureSaysWhy(t *testing.T) {
	fake := &fakeForge{connectErr: errors.New("the sign-in code was denied")}
	harness := newHarnessWithForge(t, nil, screenConnections, nil, fake)
	harness.choose(t, msg(testMessages(), clitext.SetupForgeConnect, forgeParams()))
	want := msg(testMessages(), clitext.SetupForgeFailed, clitext.Params{clitext.ParamErr: "the sign-in code was denied"})
	if text := rowsText(harness.model); !strings.Contains(text, want) {
		t.Fatalf("connections = %q, want %q", text, want)
	}
	if fake.connected {
		t.Fatal("failed sign-in left the account connected")
	}
}

func TestForgeConnectReportsEachFailureWithItsCause(t *testing.T) {
	cases := []error{
		errors.New("the sign-in code expired before it was entered"),
		errors.New("the herrscher app is not usable on this host"),
		errors.New("network is down"),
	}
	for _, cause := range cases {
		harness := newHarnessWithForge(t, nil, screenConnections, nil, &fakeForge{connectErr: cause})
		harness.choose(t, msg(testMessages(), clitext.SetupForgeConnect, forgeParams()))
		want := msg(testMessages(), clitext.SetupForgeFailed, clitext.Params{clitext.ParamErr: cause.Error()})
		if text := rowsText(harness.model); !strings.Contains(text, want) {
			t.Fatalf("cause %v: connections = %q, want %q", cause, text, want)
		}
	}
}

func TestForgeDeviceNoteIsShownWhileAwaitingTheSignIn(t *testing.T) {
	harness := newHarnessWithForge(t, nil, screenConnections, nil, &fakeForge{})
	events := make(chan tea.Msg, 1)
	harness.model.forgeNoteShown(forgeNoteMsg{note: fakeForgeNote, events: events})
	if text := rowsText(harness.model); !strings.Contains(text, fakeForgeNote) {
		t.Fatalf("connections = %q, want the device note %q", text, fakeForgeNote)
	}
}

func TestLeavingConnectionsCancelsThePendingSignIn(t *testing.T) {
	fake := &fakeForge{account: "octo", block: true, entered: make(chan struct{}), returned: make(chan struct{})}
	harness := newHarnessWithForge(t, nil, screenConnections, nil, fake)
	harness.model.connectForge()
	<-fake.entered
	harness.choose(t, harness.text(clitext.SetupConnectionsSkip))
	harness.expectScreen(t, screenHub)
	<-fake.returned
	if !errors.Is(fake.cancelled, context.Canceled) {
		t.Fatalf("sign-in context error = %v, want canceled", fake.cancelled)
	}
	if harness.model.forge.busy || harness.model.forge.awaiting {
		t.Fatalf("forge = %+v, want not busy and not awaiting after leaving", harness.model.forge)
	}
	if fake.saves != 0 || fake.connected {
		t.Fatalf("cancelled sign-in saved the account: saves %d connected %v", fake.saves, fake.connected)
	}
	fake.block = false
	harness.drive(harness.model.goTo(screenConnections))
	harness.choose(t, msg(testMessages(), clitext.SetupForgeConnect, forgeParams()))
	if fake.saves != 1 || !fake.connected {
		t.Fatalf("reconnect after leaving: saves %d connected %v, want one save", fake.saves, fake.connected)
	}
}

func TestLeavingConnectionsDoesNotWaitForASignInThatIgnoresCancellation(t *testing.T) {
	fake := &fakeForge{stubborn: make(chan struct{}), entered: make(chan struct{}), returned: make(chan struct{})}
	t.Cleanup(func() { close(fake.stubborn) })
	harness := newHarnessWithForge(t, nil, screenConnections, nil, fake)
	harness.model.connectForge()
	<-fake.entered
	left := make(chan struct{})
	go func() {
		harness.choose(t, harness.text(clitext.SetupConnectionsSkip))
		close(left)
	}()
	select {
	case <-left:
	case <-time.After(5 * time.Second):
		t.Fatal("leaving the connections screen waited for a sign-in that ignores cancellation")
	}
	harness.expectScreen(t, screenHub)
	if harness.model.forge.busy || harness.model.forge.awaiting {
		t.Fatalf("forge = %+v, want not busy and not awaiting after leaving", harness.model.forge)
	}
}

func TestForgeSignInFinishesWhileNobodyReadsItsEvents(t *testing.T) {
	fake := &fakeForge{account: "octo", link: fakeForgeLink, note: fakeForgeNote}
	harness := newHarnessWithForge(t, nil, screenConnections, nil, fake)
	harness.model.connectForge()
	finished := harness.model.forge.finished
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("the sign-in goroutine blocked on an event nobody reads")
	}
	if fake.saves != 1 {
		t.Fatalf("saves = %d, want the sign-in completed", fake.saves)
	}
}

func TestConnectionsListForgeFirstInTheHub(t *testing.T) {
	harness := newHarnessWithForge(t, nil, screenHub, nil, &fakeForge{})
	sections := harness.model.sections()
	if len(sections) == 0 || sections[0].screen != screenConnections {
		t.Fatalf("sections = %+v, want connections first", sections)
	}
}
