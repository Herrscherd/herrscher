package manager

import (
	"context"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func gatewaysHandler(t *testing.T, sessions ...state.Session) (*Handler, *state.State) {
	t.Helper()
	h, _, _, _, _, st := newTestHandler(t, "category")
	h.SetGatewayKinds([]string{"forum", "chat", terminalPlace})
	for idx := range sessions {
		if err := st.AddSession(sessions[idx]); err != nil {
			t.Fatal(err)
		}
	}
	return h, st
}

func gatewaysInput(operands ...string) contracts.Input {
	return contracts.Input{Args: make(map[string]string), Rest: operands}
}

func TestSessionGatewaysRebindsASession(t *testing.T) {
	h, st := gatewaysHandler(t, state.Session{Name: "triage", ChannelID: "c1", Gateways: []string{"chat"}})
	out, err := cli.Plain(h.sessionGatewaysRun(context.Background(), gatewaysInput("triage", "forum", "chat")))
	if err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("triage")
	if !slices.Equal(sess.Gateways, []string{"forum", "chat"}) || !strings.Contains(out, "forum, chat") {
		t.Fatalf("triage after session gateways = %+v, reply %q, want it bound to [forum chat]", sess, out)
	}
}

func TestSessionGatewaysBindsADormantSessionNamedByFlagWithCommaSeparatedKinds(t *testing.T) {
	h, st := gatewaysHandler(t, state.Session{Name: "triage", ChannelID: "c1"})
	input := gatewaysInput("Forum,chat", "forum")
	input.Args[nameParam] = "triage"
	if _, err := h.sessionGatewaysRun(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("triage"); !slices.Equal(sess.Gateways, []string{"forum", "chat"}) {
		t.Fatalf("triage after session gateways = %+v, want it bound to [forum chat]", sess)
	}
}

func TestSessionGatewaysKeepsTheTerminalOfABindingThatHadIt(t *testing.T) {
	h, st := gatewaysHandler(t, state.Session{Name: "triage", ChannelID: "c1", Gateways: []string{"chat", terminalPlace}})
	if _, err := h.sessionGatewaysRun(context.Background(), gatewaysInput("triage", "forum")); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("triage"); !slices.Equal(sess.Gateways, []string{"forum", terminalPlace}) {
		t.Fatalf("triage after session gateways forum = %+v, want [forum terminal]: the command replaces the channel gateways only", sess)
	}
}

func TestSessionGatewaysAnswersAlreadyBoundForTheSameKindsInAnotherOrder(t *testing.T) {
	h, st := gatewaysHandler(t, state.Session{Name: "triage", ChannelID: "c1", Gateways: []string{"forum", "chat", terminalPlace}})
	out, err := cli.Plain(h.sessionGatewaysRun(context.Background(), gatewaysInput("triage", "chat", "forum")))
	if err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("triage")
	if !strings.Contains(out, "already bound") || !slices.Equal(sess.Gateways, []string{"forum", "chat", terminalPlace}) {
		t.Fatalf("reordered session gateways = %q, triage %+v, want already bound and the binding untouched", out, sess)
	}
}

func TestSessionGatewaysWarnsAboutAGatewayTheRunningDaemonDoesNotServe(t *testing.T) {
	h, st := gatewaysHandler(t, state.Session{Name: "triage", ChannelID: "c1", Gateways: []string{"chat"}})
	h.SetRunningGateways([]string{"chat", terminalPlace})
	out, err := cli.Plain(h.sessionGatewaysRun(context.Background(), gatewaysInput("triage", "forum", "chat")))
	if err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("triage")
	if !slices.Equal(sess.Gateways, []string{"forum", "chat"}) || !strings.Contains(out, "does not serve forum,") {
		t.Fatalf("session gateways naming a stopped forum = %q, triage %+v, want it bound with a warning naming forum only", out, sess)
	}
}

func TestSessionGatewaysSaysARunningTurnIsInterrupted(t *testing.T) {
	h, _ := gatewaysHandler(t, state.Session{Name: "triage", ChannelID: "c1", Gateways: []string{"chat"}})
	out, err := cli.Plain(h.sessionGatewaysRun(context.Background(), gatewaysInput("triage", "forum")))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "interrupting a turn in progress") || strings.Contains(out, "does not serve") {
		t.Fatalf("session gateways reply = %q, want the restart warning and no gateway warning outside a daemon", out)
	}
}

func TestSessionGatewaysRefusesWhatIsNotAChannelBinding(t *testing.T) {
	for _, tc := range []struct {
		name     string
		operands []string
		want     string
	}{
		{"unknown kind", []string{"triage", "mail"}, "unknown gateway kind mail; the channel gateways this build knows: forum, chat"},
		{"terminal kind", []string{"triage", "chat", "terminal"}, "terminal is not a channel gateway"},
		{"no kind", []string{"triage"}, "name at least one gateway kind"},
		{"terminal-only session", []string{"local", "chat"}, "lives in the terminal only"},
		{"unknown session", []string{"ghost", "chat"}, "ghost"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, st := gatewaysHandler(t,
				state.Session{Name: "triage", ChannelID: "c1", Gateways: []string{"chat"}},
				state.Session{Name: "local", ChannelID: "terminal/local", Gateways: []string{terminalPlace}})
			_, err := h.sessionGatewaysRun(context.Background(), gatewaysInput(tc.operands...))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("session gateways %v = %v, want a refusal containing %q", tc.operands, err, tc.want)
			}
			if sess, _ := st.FindSession("triage"); !slices.Equal(sess.Gateways, []string{"chat"}) {
				t.Fatalf("a refused session gateways rebound triage: %+v", sess)
			}
		})
	}
}
