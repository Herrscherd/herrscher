package agentcmd_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent/agentcmd"
)

var errPlatformDown = errors.New("platform down")

const slowPlatformCeiling = 3 * time.Second

type fakeDesk struct {
	standing   gateway.BotStanding
	err        error
	block      bool
	writes     []gateway.BotProfileChange
	writeErr   error
	blockWrite bool
	refreshes  int
	refreshErr error
	placeIDs   map[string]string
	placeErr   error
}

func (f *fakeDesk) FindBotPlace(_ context.Context, _, text string) (string, error) {
	if f.placeErr != nil {
		return "", f.placeErr
	}
	identifier, found := f.placeIDs[text]
	if !found {
		return "", gateway.ErrUnknownBotPlace
	}
	return identifier, nil
}

func (f *fakeDesk) BotStanding(ctx context.Context, _ string, _ i18n.Language) (gateway.BotStanding, error) {
	if f.block {
		<-ctx.Done()
		return gateway.BotStanding{}, ctx.Err()
	}
	return f.standing, f.err
}

func (f *fakeDesk) WriteBotProfile(ctx context.Context, _ string, change gateway.BotProfileChange) error {
	if f.blockWrite {
		<-ctx.Done()
		return ctx.Err()
	}
	f.writes = append(f.writes, change)
	return f.writeErr
}

func (f *fakeDesk) RenameBot(context.Context, string, string) error {
	return nil
}

func (f *fakeDesk) RefreshBot(context.Context, string) error {
	f.refreshes++
	return f.refreshErr
}

func fullStanding() gateway.BotStanding {
	connectedAt := time.Date(2026, 5, 4, 9, 30, 0, 0, time.UTC)
	return gateway.BotStanding{
		Handle:      "rin-bot",
		Server:      "studio",
		ConnectedAt: connectedAt,
		Latency:     42 * time.Millisecond,
		Profile:     gateway.BotProfile{About: "a careful helper", Nickname: "Rin"},
		Application: gateway.BotApplication{ID: "app-7", InviteURL: "https://example.test/invite", Intents: []gateway.BotIntent{{Name: "messages", Granted: true}}},
		Places:      []gateway.BotPlace{{Name: "hall", Trigger: "mention", Reply: "thread", Answers: true}},
		Commands:    gateway.BotCommands{Registered: true, Items: []gateway.BotCommand{{Name: "ask", Description: []gateway.BotText{{Text: "ask rin"}}}}},
		Limits:      gateway.BotLimits{Message: 2000},
		Permissions: []gateway.BotPermission{{Name: "read", Granted: true, Consequence: "reads the hall"}},
		Events:      []gateway.BotEvent{{At: connectedAt, Text: []gateway.BotText{{Text: "came online", Kind: gateway.BotTextStrong}}}},
	}
}

func showJSON(t *testing.T, opened *desk, argv ...string) map[string]any {
	t.Helper()
	var shown map[string]any
	if err := json.Unmarshal([]byte(opened.must(t, argv...)), &shown); err != nil {
		t.Fatal(err)
	}
	return shown
}

func childOf(t *testing.T, shown map[string]any, field string) map[string]any {
	t.Helper()
	child, found := shown[field].(map[string]any)
	if !found {
		t.Fatalf("%s = %v, want an object", field, shown[field])
	}
	return child
}

func TestBotShowReadsPlatformAndDaemonFacts(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{standing: fullStanding()}
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	if shown["gateway"] != runningGateway || shown["handle"] != "rin-bot" || shown["server"] != "studio" {
		t.Fatalf("identity = %v", shown)
	}
	if shown["active"] != true || shown["partial"] != false {
		t.Fatalf("active and partial = %v %v", shown["active"], shown["partial"])
	}
	if shown["connectedAt"] != "2026-05-04T09:30:00Z" || shown["latencyMs"] != float64(42) {
		t.Fatalf("connection = %v %v", shown["connectedAt"], shown["latencyMs"])
	}
	access := childOf(t, shown, "access")
	if access["unknown"] != "ignore" {
		t.Fatalf("access = %v", access)
	}
	limits := childOf(t, shown, "limits")
	if limits["messageLength"] != float64(2000) {
		t.Fatalf("limits = %v", limits)
	}
	places, listed := shown["places"].([]any)
	if !listed || len(places) != 1 {
		t.Fatalf("places = %v", shown["places"])
	}
	if place, isObject := places[0].(map[string]any); !isObject || place["answers"] != true {
		t.Fatalf("places = %v", places)
	}
}

func TestBotShowOmitsFactsTheDaemonDoesNotKnow(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	for _, absent := range []string{"handle", "server", "connectedAt", "latencyMs", "presence", "application", "places", "commands", "permissions", "events", "roles", "rolesScope", "approvers", "sensitiveWaits", "showsSession", "session"} {
		if _, found := shown[absent]; found {
			t.Fatalf("%s = %v, want it omitted", absent, shown[absent])
		}
	}
	profile := childOf(t, shown, "profile")
	if len(profile) != 2 || profile["inheritsImage"] != false || profile["inheritsName"] != false {
		t.Fatalf("profile = %v, want only inheritsImage and inheritsName false", profile)
	}
	if shown["partial"] != false {
		t.Fatalf("partial = %v", shown["partial"])
	}
}

func TestBotShowOmitsUnmeasuredFacts(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	standing := fullStanding()
	standing.Latency = 0
	standing.ConnectedAt = time.Time{}
	opened.platform = &fakeDesk{standing: standing}
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	for _, absent := range []string{"latencyMs", "connectedAt"} {
		if _, found := shown[absent]; found {
			t.Fatalf("%s = %v, want it omitted", absent, shown[absent])
		}
	}
	profile := childOf(t, shown, "profile")
	if _, found := profile["banner"]; found {
		t.Fatalf("banner = %v, want it omitted without an image", profile["banner"])
	}
}

func TestBotShowLeavesThePlatformOutWhenNoOwnBot(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{err: gateway.ErrNoOwnBot}
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	if shown["partial"] != false || shown["handle"] != nil {
		t.Fatalf("daemon facts only, got %v", shown)
	}
}

func TestBotShowPartialWhenThePlatformFails(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{err: errPlatformDown}
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	if shown["partial"] != true || shown["gateway"] != runningGateway || shown["active"] != true {
		t.Fatalf("daemon facts with partial, got %v", shown)
	}
}

func TestBotShowKeepsThePartialFlagOfThePlatform(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	standing := fullStanding()
	standing.Partial = true
	opened.platform = &fakeDesk{standing: standing}
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	if shown["partial"] != true || shown["handle"] != "rin-bot" {
		t.Fatalf("partial platform, got %v", shown)
	}
}

func TestBotShowStopsWaitingForASlowPlatform(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{block: true}
	start := time.Now()
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	if elapsed := time.Since(start); elapsed > slowPlatformCeiling {
		t.Fatalf("waited %v for a slow platform", elapsed)
	}
	if shown["partial"] != true {
		t.Fatalf("slow platform, got %v", shown)
	}
}

func TestBotShowNamesTheVaultAndTheMaskedToken(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.held = &agentcmd.BotCredential{Masked: "abcd••••••", Vault: true}
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	application := childOf(t, shown, "application")
	if application["token"] != "abcd••••••" || application["store"] != "vault" {
		t.Fatalf("application = %v", application)
	}
}

func TestBotShowOmitsTheStoreWhenTheTokenIsNotInTheVault(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.held = &agentcmd.BotCredential{Masked: "abcd••••••"}
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	application := childOf(t, shown, "application")
	if _, found := application["store"]; found || application["token"] != "abcd••••••" {
		t.Fatalf("application = %v", application)
	}
}

func TestBotShowAcceptsTheOperands(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	shown := showJSON(t, opened, "bot", "show", rin, runningGateway, "--json")
	if shown["gateway"] != runningGateway {
		t.Fatalf("operands = %v", shown)
	}
}

func TestBotShowWritesAShortLineInText(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	text := opened.must(t, "bot", "show", rin, runningGateway)
	if text != "bot of rin on chat: active" {
		t.Fatalf("text = %q", text)
	}
}

func TestBotShowTextNamesAPartialRead(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{err: errPlatformDown}
	text := opened.must(t, "bot", "show", rin, runningGateway)
	if !strings.Contains(text, "not read in full") {
		t.Fatalf("text = %q", text)
	}
}

func TestBotShowRefusesAnUnknownGateway(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	err := opened.refused(t, "bot", "show", rin, stoppedGateway)
	requireKey(t, err, clitext.HostErrBotGateway)
}

func TestBotShowRefusesAnUnknownAgent(t *testing.T) {
	opened := newDesk(t, runningGateway)
	if err := opened.refused(t, "bot", "show", "ghost", runningGateway); !strings.Contains(err.Error(), "ghost") {
		t.Fatalf("refusal = %v, want it to name the agent", err)
	}
}
