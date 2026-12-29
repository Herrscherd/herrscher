package host

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/backstage"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func backstageRulesHub(t *testing.T, adjustments ...func(*hubNeeds)) (*hub, string) {
	t.Helper()
	sessions := []state.Session{
		{Name: "revue", Person: "person-user:sam", ChannelID: "c-revue"},
		{Name: "release", Person: "person-user:sam", ChannelID: "c-release"},
		{Name: "w1", Person: "person-user:alex", ChannelID: "c-w1", Parent: "revue"},
	}
	st := authzState(t, sessions, map[string]string{"user:sam": "member", "user:alex": "viewer"})
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, sessionLogTestLeaf(t)); err != nil {
		t.Fatal(err)
	}
	h := authzHubOver(t, st, reg, adjustments...)
	partDir := t.TempDir()
	for _, name := range []string{"revue", "release", "w1"} {
		appendBackstage(t, st, partDir, name, transcripts.Entry{Ts: "2026-01-01T10:00:00Z", Role: "user", Text: name + " entry", From: "lead", Genre: exchange.Brief})
	}
	return h, partDir
}

func sessionLogTestLeaf(t *testing.T) command.Command {
	t.Helper()
	var failures []error
	name := cli.TreeName("log", &failures)
	if len(failures) > 0 {
		t.Fatal(errors.Join(failures...))
	}
	return command.Leaf(name, contracts.EffectRead, func(context.Context, command.Input) (contracts.Result, error) {
		return contracts.DataResult("ran"), nil
	}).Role(contracts.RoleViewer).Sessions(command.SessionReads).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true)
}

func TestBackstageAdmissionFollowsTheRealRules(t *testing.T) {
	cases := []struct {
		name    string
		ctx     func(context.Context) context.Context
		target  string
		hidden  bool
		entries []string
	}{
		{
			name:    "member reads its own person's session",
			ctx:     func(ctx context.Context) context.Context { return contracts.WithPrincipal(ctx, "user:sam") },
			target:  "release",
			entries: []string{"release entry"},
		},
		{
			name:    "viewer of another person is refused the parent and the child of another person",
			ctx:     func(ctx context.Context) context.Context { return contracts.WithPrincipal(ctx, "user:alex") },
			target:  "revue",
			hidden:  true,
			entries: []string{"w1 entry"},
		},
		{
			name: "agent outside the subtree reads nothing of the parent",
			ctx: func(ctx context.Context) context.Context {
				return authz.WithPrincipal(ctx, authz.SessionPrincipal("release"))
			},
			target:  "revue",
			hidden:  true,
			entries: nil,
		},
		{
			name:    "member reading a parent with a child of another person hides only that child",
			ctx:     func(ctx context.Context) context.Context { return contracts.WithPrincipal(ctx, "user:sam") },
			target:  "revue",
			hidden:  true,
			entries: []string{"revue entry"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, partDir := backstageRulesHub(t)
			view, err := newBackstage(h.st, partDir, h.door.admitTranscriptRead).Read(tc.ctx(context.Background()), tc.target, 10)
			if err != nil {
				t.Fatalf("backstage: %v", err)
			}
			if view.Hidden != tc.hidden {
				t.Fatalf("hidden = %v, want %v (view %+v)", view.Hidden, tc.hidden, view)
			}
			if got := lineTexts(view.Lines); !slices.Equal(got, tc.entries) {
				t.Fatalf("entries = %v, want %v", got, tc.entries)
			}
		})
	}
}

func TestAdmitTranscriptReadNeverOpensAQuestionToTheOperator(t *testing.T) {
	approvals := testApprovals(t)
	waiting := fillPendingApprovals(t, approvals)
	h, _ := backstageRulesHub(t, func(needs *hubNeeds) {
		needs.asked = newConsent(clitext.NewMessages(), fixedLanguage(i18n.English), io.Discard, needs.store, nil, approvals)
	})

	err := h.door.admitTranscriptRead(contracts.WithPrincipal(context.Background(), "user:alex"), "revue")
	if !roleRefusals().Contains(err) {
		t.Fatalf("admitTranscriptRead error = %v, want an access refusal", err)
	}
	var denied *admission.DeniedError
	if errors.As(err, &denied) && denied.Reason != "" {
		t.Fatalf("the refusal carries an operator decision (%q), so the desk was asked", denied.Reason)
	}
	if len(approvals.Waiting()) != waiting {
		t.Fatalf("pending approvals = %d, want the %d already waiting and no new one", len(approvals.Waiting()), waiting)
	}
}

func fillPendingApprovals(t *testing.T, approvals *approvaldesk.Desk) int {
	t.Helper()
	for idx := range 5 {
		askAndWait(t, approvals, "autre", approval.Request{Tool: "Bash", Subject: "make " + strconv.Itoa(idx)})
	}
	return len(approvals.Waiting())
}

func lineTexts(lines []backstage.Line) []string {
	var texts []string
	for idx := range lines {
		texts = append(texts, lines[idx].Text)
	}
	return texts
}

func TestSessionSendFromASessionCarriesItsExchange(t *testing.T) {
	gateway := &backstageGateway{}
	var tapped []contracts.Event
	agent := newStandInAgent()
	d := testDriver(driverNeeds{
		sink:      sessionSink{Transcript: func(transcripts.Entry) error { return nil }},
		publish:   func(e contracts.Event) { tapped = append(tapped, e) },
		terms:     func() modelcatalog.Terms { return modelcatalog.Terms{Rates: spruceRates()} },
		name:      "w1",
		following: followedBy(plugin.GatewaySet{Gateway: gateway, Reader: gateway}),
		link:      agent.link(),
	})
	sessions := idleTable()
	sessions.register(d)
	input := command.Input{Args: map[string]string{paramName: "w1", "text": "corrige X"}}

	if _, err := sessionLeafFor(verbSend, sessionSendLeaf(testSessionLeafNames(), sessions)).Run(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), input); err != nil {
		t.Fatalf("send from a session: %v", err)
	}
	item, ok := d.Backlog.Next()
	if !ok || item.Exchange != (exchange.Exchange{From: "lead", Genre: exchange.Message}) {
		t.Fatalf("queued exchange = %+v, want from lead, genre message", item.Exchange)
	}
	agent.isLeftWithoutAnswer(t, d, item)
	if hasHumanText(gateway.events, "corrige X") {
		t.Fatalf("the session message reached a gateway: %+v", gateway.events)
	}
	if !hasHumanText(tapped, "corrige X") {
		t.Fatalf("the tap did not receive the session message: %+v", tapped)
	}
}

func TestSessionSendFromAnOperatorKeepsTheHumanPath(t *testing.T) {
	gateway := &backstageGateway{}
	d := testDriver(driverNeeds{
		name:      "w1",
		following: followedBy(plugin.GatewaySet{Gateway: gateway, Reader: gateway}),
		link:      bridgelink.New(make(chan contracts.Event, 8), make(chan contracts.Event, 1)),
	})
	sessions := idleTable()
	sessions.register(d)
	input := command.Input{Args: map[string]string{paramName: "w1", "text": "bonjour"}}

	if _, err := sessionLeafFor(verbSend, sessionSendLeaf(testSessionLeafNames(), sessions)).Run(context.Background(), input); err != nil {
		t.Fatalf("send from the operator: %v", err)
	}
	item, ok := d.Backlog.Next()
	if !ok || item.Exchange != (exchange.Exchange{}) || eventview.Of(item.Event).Who != "you" {
		t.Fatalf("queued item = %+v, want no exchange and author you", item)
	}
	if item.Event.Body.Type() != contracts.EventInput {
		t.Fatalf("queued event type = %v, want input", item.Event.Body.Type())
	}
}

func TestAbandonedSessionMessageReachesOnlyTheTap(t *testing.T) {
	gateway := &backstageGateway{}
	var tapped []contracts.Event
	d := testDriver(driverNeeds{
		name:      "w1",
		following: followedBy(plugin.GatewaySet{Gateway: gateway, Reader: gateway}),
		link:      bridgelink.New(make(chan contracts.Event, 8), make(chan contracts.Event, 1)),
		publish:   func(e contracts.Event) { tapped = append(tapped, e) },
	})
	item := backlog.Item{
		Event:    contracts.Event{Body: contracts.InputEvent{Who: "lead", Text: "corrige X"}},
		Exchange: exchange.Exchange{From: "lead", Genre: exchange.Message},
	}

	d.Backlog.Abandon(context.Background(), item)
	if len(tapped) == 0 {
		t.Fatal("the tap did not receive the abandoned session message")
	}
	if len(gateway.events) != 0 {
		t.Fatalf("an abandoned session message reached a gateway: %+v", gateway.events)
	}
}
