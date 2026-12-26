package host

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/session/handover"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func acceptAnyAccount(context.Context, contracts.Input) error { return nil }

type handoverHost struct {
	assembly handoverAssembly
	briefed  []string
	created  []contracts.Input
}

func newHandoverHost(t *testing.T, source state.Session) *handoverHost {
	t.Helper()
	store := connectionTestState(t)
	if err := store.AddSessionInSlot(source, nil); err != nil {
		t.Fatal(err)
	}
	messages := clitext.NewMessages()
	h := &handoverHost{}
	h.assembly = handoverAssembly{
		lang:     fixedLanguage(i18n.English),
		reg:      cli.NewRegistry(messages),
		store:    store,
		sessions: newSessionTable(messages, nil, nil),
		ask: func(_ context.Context, session, _ string) (string, error) {
			h.briefed = append(h.briefed, session)
			return "BRIEF of " + session, nil
		},
		checkAccount: acceptAnyAccount,
	}
	create := contracts.Leaf(mustName(t, verbCreate), contracts.EffectWrite, func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		h.created = append(h.created, input)
		name := input.Get(paramName)
		if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c2", Vendor: input.Get("vendor")}, nil); err != nil {
			return contracts.Result{}, err
		}
		h.assembly.sessions.register(testDriver(driverNeeds{name: name, queueCapacity: 4}))
		return cli.Data("created", nil)
	})
	if err := h.assembly.reg.Mount(contracts.Native(), contracts.Family(mustName(t, nsSession), contracts.RoleOperator, create)); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *handoverHost) run(ctx context.Context, t *testing.T, args map[string]string) (string, error) {
	t.Helper()
	leaf := sessionHandoffCmd(testSessionLeafNames(), h.assembly)
	return plain(sessionLeafFor("handoff", leaf).Run(ctx, contracts.Input{Args: args}))
}

func handedSource() state.Session {
	return state.Session{Person: authz.LocalPersonID, Name: "alpha", ChannelID: "c1", Vendor: backendfixture.Kind, Connection: "banyan:work"}
}

func TestTheHandoffCommandKeepsTheSourceConnection(t *testing.T) {
	h := newHandoverHost(t, handedSource())
	text, err := h.run(WithLocalOperator(t.Context()), t, map[string]string{paramName: "alpha", "to": "beta", "vendor": backendfixture.Kind})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "created") || !strings.Contains(text, "BRIEF of alpha") {
		t.Fatalf("answer = %q, want the reply of the creation and the brief", text)
	}
	opened, found := h.assembly.store.FindSession("beta")
	if !found || opened.Connection != "banyan:work" {
		t.Fatalf("beta = %+v, found = %v, want it on the connection of alpha", opened, found)
	}
}

func TestTheHandoffCommandRefusesAnUnknownHostBeforeTheBrief(t *testing.T) {
	h := newHandoverHost(t, handedSource())
	_, err := h.run(WithLocalOperator(t.Context()), t, map[string]string{paramName: "alpha", "to": "beta", "host": "nowhere"})
	if err == nil || !strings.Contains(err.Error(), "nowhere") {
		t.Fatalf("err = %v, want the unknown host named", err)
	}
	if len(h.briefed) != 0 || len(h.created) != 0 {
		t.Fatalf("briefed %v and created %v, want nothing", h.briefed, h.created)
	}
}

func TestAnOpeningBecomesTheArgumentsOfACreation(t *testing.T) {
	for name, tc := range map[string]struct {
		opening handover.Opening
		want    map[string]string
	}{
		"only what is set": {
			handover.Opening{Name: "beta"},
			map[string]string{paramName: "beta"},
		},
		"everything": {
			handover.Opening{
				Name: "beta", Account: "work", Parent: "alpha",
				Destination: handover.Destination{Project: "site", Model: "m1", Vendor: "cedar", Host: "spare", Under: "cat", Channel: "123"},
			},
			map[string]string{
				paramName: "beta", "account": "work", "parent": "alpha", "project": "site", "model": "m1",
				"vendor": "cedar", "host": "spare", "under": "cat", "channel-id": "123",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := creationInput(tc.opening).Args; !sameJSON(t, got, tc.want) {
				t.Fatalf("arguments = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestOnlyARefusalOfTheAccountIsBlamedOnIt(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{accounts.ErrNotFound, true},
		{launch.ErrAccountVendor, true},
		{&account.AbsentError{Vendor: "banyan", Name: "work", Host: "box"}, true},
		{context.Canceled, false},
	} {
		if got := (handoverOpenings{}).RefusesAccount(fmt.Errorf("refused: %w", tc.err)); got != tc.want {
			t.Fatalf("RefusesAccount(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

func TestTheHandedSessionSpeaksItsOwnLanguageOrTheOperators(t *testing.T) {
	store := languageStore(
		t,
		state.Session{Person: authz.LocalPersonID, Name: "own", Language: "fr"},
		state.Session{Person: authz.LocalPersonID, Name: "bare"},
	)
	for _, tc := range []struct {
		session  string
		operator i18n.Language
		want     i18n.Language
	}{
		{"own", i18n.English, i18n.French},
		{"bare", i18n.English, i18n.English},
		{"bare", i18n.French, i18n.French},
		{"bare", 0, 0},
	} {
		handed := handedSessions{store: store, lang: fixedLanguage(tc.operator)}
		session, found := handed.Find(tc.session)
		if !found || session.Language != tc.want {
			t.Fatalf("%s under %v = %+v, found = %v, want it in %v", tc.session, tc.operator, session, found, tc.want)
		}
	}
	if session, found := (handedSessions{store: store, lang: testLanguage()}).Find("ghost"); found {
		t.Fatalf("ghost = %+v, want no session", session)
	}
}

func TestARemoteAccountIsRefusedWithTheCommandToRetry(t *testing.T) {
	source := handedSource()
	source.Account = "work"
	h := newHandoverHost(t, source)
	h.assembly.checkAccount = func(context.Context, contracts.Input) error { return launch.ErrAccountVendor }
	_, err := h.run(WithLocalOperator(t.Context()), t, map[string]string{paramName: "alpha", "to": "beta"})
	if !errors.Is(err, launch.ErrAccountVendor) || !strings.Contains(err.Error(), `herrscher session handoff --name alpha --to beta --account ""`) {
		t.Fatalf("err = %v, want the refused account and the command to retry", err)
	}
	if len(h.briefed) != 0 || len(h.created) != 0 {
		t.Fatalf("briefed %v and created %v, want nothing", h.briefed, h.created)
	}
}

func TestTheAccountMissingOnAHostIsRefusedWithTheCommandThatSignsItIn(t *testing.T) {
	source := handedSource()
	source.Account = "work"
	h := newHandoverHost(t, source)
	h.assembly.checkAccount = func(context.Context, contracts.Input) error {
		return &account.AbsentError{Vendor: "banyan", Name: "work", Host: "box"}
	}
	_, err := h.run(WithLocalOperator(t.Context()), t, map[string]string{paramName: "alpha", "to": "beta"})
	if !errors.Is(err, account.ErrAbsentThere) {
		t.Fatalf("err = %v, want the refusal of the account", err)
	}
	for _, want := range []string{`inherited from session "alpha"`, "herrscher account add banyan work --host box"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %q, want it to contain %q", err, want)
		}
	}
}

func TestTheAccountIsCheckedForTheCallerOfTheHandoff(t *testing.T) {
	for _, caller := range []authz.Principal{{ID: "chat:2"}, authz.SessionPrincipal("alpha")} {
		h := newHandoverHost(t, handedSource())
		var seen string
		h.assembly.checkAccount = func(ctx context.Context, _ contracts.Input) error {
			seen = contracts.PrincipalFrom(ctx)
			return nil
		}
		if _, err := h.run(authz.WithPrincipal(t.Context(), caller), t, map[string]string{paramName: "alpha", "to": "beta"}); err != nil {
			t.Fatal(err)
		}
		if seen != caller.ID {
			t.Fatalf("the account was checked for %q, want %q", seen, caller.ID)
		}
	}
}

func TestAgentReceivesTheHandoffCapability(t *testing.T) {
	sessionSpecs := []contracts.Spec{
		{Path: []string{"session", "handoff"}},
		{Path: []string{"session", "close"}},
	}
	specs := callableSpecs(sessionSpecs, operatorRegistryForTest(t).Index().Verb)
	summary := CapabilitySummary(specs)
	if !strings.Contains(summary, "session: handoff") {
		t.Fatalf("the agent must see session handoff in its native capabilities, got %q", summary)
	}
	if strings.Contains(summary, "close") {
		t.Fatalf("the agent must not gain verbs it is denied, got %q", summary)
	}
}
