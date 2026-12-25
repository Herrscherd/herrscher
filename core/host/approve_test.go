package host

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
)

type menuGatewayFake struct {
	fanRecorder

	channel  string
	routeErr error
	routed   []string
}

func (m *menuGatewayFake) DefaultChannel() string { return m.channel }

func (m *menuGatewayFake) RouteMenu(_ context.Context, _, _, prompt, _ string, _ []contracts.Choice) (contracts.MessageID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.routed = append(m.routed, prompt)
	if m.routeErr != nil {
		return "", m.routeErr
	}
	return "mid", nil
}

func answerApproval(approvalTab *approvaldesk.Desk, id string, decision approval.Decision) bool {
	scope := approvaldesk.Once
	if decision == approval.Deny {
		scope = approvaldesk.Refused
	}
	return approvalTab.Settle(id, approvaldesk.Answer{Scope: scope})
}

func waitingFor(approvalTab *approvaldesk.Desk, session string) int {
	n := 0
	waiting := approvalTab.Waiting()
	for index := range waiting {
		if waiting[index].Session == session {
			n++
		}
	}
	return n
}

func TestSessionDriverAskApproval(t *testing.T) {
	tests := []struct {
		name       string
		build      func() (d *sessionDriver, gw *menuGatewayFake)
		wantRouted int
		wantText   int
	}{
		{
			name: "routes a menu when the reader can route and has a channel",
			build: func() (*sessionDriver, *menuGatewayFake) {
				gw := &menuGatewayFake{channel: "chan1"}
				d := delivering(&sessionDriver{messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", audience: followedBy(contracts.GatewaySet{Gateway: gw, Reader: gw})})
				return d, gw
			},
			wantRouted: 1,
			wantText:   0,
		},
		{
			name: "falls back to text when RouteMenu errors",
			build: func() (*sessionDriver, *menuGatewayFake) {
				gw := &menuGatewayFake{channel: "chan1", routeErr: errors.New("boom")}
				d := delivering(&sessionDriver{messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", audience: followedBy(contracts.GatewaySet{Gateway: gw, Reader: gw})})
				return d, gw
			},
			wantRouted: 1,
			wantText:   1,
		},
		{
			name: "falls back to text when the reader has no channel at all",
			build: func() (*sessionDriver, *menuGatewayFake) {
				gw := &menuGatewayFake{channel: ""}
				d := delivering(&sessionDriver{messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", audience: followedBy(contracts.GatewaySet{Gateway: gw, Reader: gw})})
				return d, gw
			},
			wantRouted: 0,
			wantText:   1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, gw := tt.build()
			d.prompter().AskApproval(context.Background(), approvalview.Asked{ID: "id1", Request: approval.Request{Tool: "Bash", Subject: "rm"}, Deadline: time.Now().Add(time.Minute)})
			gw.mu.Lock()
			defer gw.mu.Unlock()
			if len(gw.routed) != tt.wantRouted {
				t.Fatalf("RouteMenu called %d times, want %d", len(gw.routed), tt.wantRouted)
			}
			if len(gw.posted) != tt.wantText {
				t.Fatalf("text fallback posted %d times, want %d", len(gw.posted), tt.wantText)
			}
		})
	}

	t.Run("no panic and nothing posted with a nil Gateway and no usable router", func(t *testing.T) {
		reader := &fanRecorder{}
		d := delivering(&sessionDriver{messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", audience: followedBy(contracts.GatewaySet{Gateway: nil, Reader: reader})})
		d.prompter().AskApproval(context.Background(), approvalview.Asked{ID: "id1", Request: approval.Request{Tool: "Bash", Subject: "rm"}, Deadline: time.Now().Add(time.Minute)})
		reader.mu.Lock()
		defer reader.mu.Unlock()
		if len(reader.posted) != 0 {
			t.Fatalf("posted %v, want nothing: no Gateway to fall back to", reader.posted)
		}
	})
}

func TestPickRoutesApprovalValuesAwayFromTheBackend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
		approvalTab := testApprovals(t, servedTo(sessionTab))
		pol := approval.Policy{{Decision: approval.Ask, Tool: "*", Pattern: ""}}
		done := make(chan approval.Decision, 1)
		go func() {
			d, _ := askDesk(context.Background(), approvalTab, "s-no-driver", approval.Request{Tool: "Bash", Subject: "x"}, pol, approval.ModeAsk, 5*time.Second)
			done <- d
		}()
		id := awaitPending(t, approvalTab, 1)[0].ID
		if !testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, approvals: approvalTab, sessions: sessionTab}).Pick("s-no-driver", approvalview.Pick(id, approvaldesk.Refused)) {
			t.Fatal("an approval pick must be handled even with no live driver")
		}
		if d := <-done; d != approval.Deny {
			t.Fatalf("got %q, want deny", d)
		}
	})
}

func awaitPending(t *testing.T, tab *approvaldesk.Desk, want int) []approvaldesk.Waiting {
	t.Helper()
	var pending []approvaldesk.Waiting
	requireSettled(t, func() bool {
		pending = tab.Waiting()
		return len(pending) == want
	}, "the approval registered")
	return pending
}

func TestADeviceVerbFromAShellWaitsForAPersonEvenWhenARuleAllowsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		approvalTab := testApprovals(t, underTree(productionRegistry(t)))
		pol := approval.Policy{{Decision: approval.Allow, Tool: "Bash", Pattern: "herrscher device*"}}
		req := approval.Request{Tool: "Bash", Subject: "herrscher device approve ABCDE-FGHJK"}
		done := make(chan approval.Decision, 1)
		go func() {
			d, _ := askDesk(context.Background(), approvalTab, "s1", req, pol, approval.ModeBypass, 5*time.Second)
			done <- d
		}()
		id := awaitPending(t, approvalTab, 1)[0].ID
		if !answerApproval(approvalTab, id, approval.Deny) {
			t.Fatal("answerApproval reported no such request")
		}
		if d := <-done; d != approval.Deny {
			t.Fatalf("got %q: a rule and bypass must not decide a device verb for the person", d)
		}
	})
}
