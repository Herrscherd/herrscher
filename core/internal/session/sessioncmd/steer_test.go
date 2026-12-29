package sessioncmd

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/livetest"
)

const stageKind = "oak"

type instructedStage struct {
	last string
}

func (s *instructedStage) Compact(_ context.Context, req backend.CompactRequest, _ func(backend.Event)) (backend.CompactResult, error) {
	s.last = req.Instruction
	return backend.CompactResult{}, nil
}

type steered struct {
	session *live.Session
	stage   *instructedStage
}

func steering(t *testing.T, vendor string) steered {
	t.Helper()
	stage := &instructedStage{}
	policy, err := compaction.NewPolicy(t.Context(), compaction.Settings{
		Messages: clitext.NewMessages(),
		Percent:  new(compaction.DefaultPercent),
		Stack:    []string{stageKind},
		Backends: []plugin.Plugin{{Manifest: contracts.Manifest{
			Kind:         backendfixture.Kind,
			Category:     contracts.CategoryBackend,
			Capabilities: contracts.Capabilities{Compactor: true, HistoryEditor: true},
		}}},
		Compactors: []plugin.Plugin{{
			Manifest:  contracts.Manifest{Kind: stageKind, Category: contracts.CategoryCompactor},
			Compactor: func(context.Context, contracts.PluginConfig) (backend.Compactor, error) { return stage, nil },
		}},
		Getenv: func(string) string { return "" },
		Warn:   func(error, clitext.Key, map[string]any) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	session := livetest.Session("api", func(needs *live.Needs) {
		needs.Capacity = 1
		needs.Compaction.Policy = policy
		needs.Compaction.Model = func() compaction.Model { return compaction.Model{Vendor: vendor} }
	})
	return steered{session: session, stage: stage}
}

func (s steered) steer(t *testing.T, args ...string) (string, error) {
	t.Helper()
	needs := SteerNeeds{
		Messages:    clitext.NewMessages(),
		Language:    speaking(i18n.French),
		Recorded:    func(name string) bool { return name == "api" || name == "asleep" },
		Live:        livetest.Table(s.session),
		RunsGateway: func(string) bool { return false },
	}
	return dispatch(t.Context(), t, func(_ *clitext.Messages, name naming) []command.Command {
		return []command.Command{Interrupt(name, needs), Compact(name, needs), Context(name("context"), needs)}
	}, i18n.French, args...)
}

func (s steered) runQueued(t *testing.T) string {
	t.Helper()
	if _, ok := s.session.Backlog.Next(); !ok {
		t.Fatal("no compaction waits in the queue")
	}
	s.session.Compaction.Manual(t.Context())
	return s.stage.last
}

func TestCompactQueuesACompactionWithItsInstruction(t *testing.T) {
	api := steering(t, backendfixture.Kind)
	if _, err := api.steer(t, "compact", "--name", "api", "--instruction", "garde les décisions", "--origin", "terminal"); err != nil {
		t.Fatal(err)
	}
	queued, _ := api.session.Backlog.Next()
	if queued.Event.Body.Type() != contracts.EventCompactNow || queued.Origin.Gateway != "terminal" {
		t.Fatalf("queued %q from %q, want a compaction from the terminal", queued.Event.Body.Type(), queued.Origin.Gateway)
	}
	api.session.Compaction.Manual(t.Context())
	if api.stage.last != "garde les décisions" {
		t.Fatalf("instruction = %q, want the typed one", api.stage.last)
	}
}

func TestCompactRefusesABackendThatCannotSummarise(t *testing.T) {
	api := steering(t, "thirdkind")
	if _, err := api.steer(t, "compact", "--name", "api"); !errors.Is(err, compaction.ErrUnsupported) {
		t.Fatalf("err = %v, want compaction.ErrUnsupported", err)
	}
	if api.session.Backlog.Len() != 0 {
		t.Fatal("a refused compaction must not reach the turn queue")
	}
}

func TestAnEmptyCompactRequestKeepsTheQueuedInstruction(t *testing.T) {
	api := steering(t, backendfixture.Kind)
	if _, err := api.steer(t, "compact", "--name", "api", "--instruction", "focus sur l'API"); err != nil {
		t.Fatal(err)
	}
	reply, err := api.steer(t, "compact", "--name", "api")
	if err != nil {
		t.Fatal(err)
	}
	if want := "compaction de \"api\" déjà en file : fusionnée avec la demande en attente, la consigne en file est conservée"; reply != want {
		t.Fatalf("reply = %q, want %q", reply, want)
	}
	if got := api.runQueued(t); got != "focus sur l'API" {
		t.Fatalf("instruction = %q, want the queued one kept", got)
	}
}

func TestCompactRequestsForOneSessionAreMerged(t *testing.T) {
	api := steering(t, backendfixture.Kind)
	if reply, err := api.steer(t, "compact", "--name", "api", "--instruction", "first"); err != nil || reply != "" {
		t.Fatalf("first request = %q, %v, want no output and no error", reply, err)
	}
	reply, err := api.steer(t, "compact", "--name", "api", "--instruction", "latest")
	if err != nil || reply == "" {
		t.Fatalf("second request = %q, %v, want the operator told it was merged", reply, err)
	}
	if waiting := api.session.Backlog.Len(); waiting != 1 {
		t.Fatalf("queue holds %d compactions for one session, want 1", waiting)
	}
	if got := api.runQueued(t); got != "latest" {
		t.Fatalf("instruction = %q, want the most recent one", got)
	}
	if _, err := api.steer(t, "compact", "--name", "api", "--instruction", "after"); err != nil {
		t.Fatalf("request after the queued one ran: %v", err)
	}
	if waiting := api.session.Backlog.Len(); waiting != 1 {
		t.Fatalf("a request after the pending one was taken queued %d items, want 1", waiting)
	}
}

func TestSteeringNamesTheSessionItDoesNotFind(t *testing.T) {
	api := steering(t, backendfixture.Kind)
	for _, verb := range []string{"compact", "context"} {
		_, err := api.steer(t, verb, "--name", "ghost")
		if missing, ok := errors.AsType[*roster.NotFoundError](err); !ok || missing.Name != "ghost" {
			t.Fatalf("%s of an unknown session = %v, want it reported as missing", verb, err)
		}
		_, err = api.steer(t, verb, "--name", "asleep")
		if stopped, ok := errors.AsType[*live.NotRunningError](err); !ok || stopped.Name != "asleep" {
			t.Fatalf("%s of a session that does not run = %v, want it reported as not running", verb, err)
		}
	}
}

func TestInterruptSaysWhenNoTurnIsInFlight(t *testing.T) {
	api := steering(t, backendfixture.Kind)
	_, err := api.steer(t, "interrupt", "--name", "asleep")
	if refusal, ok := errors.AsType[*live.NoTurnError](err); !ok || refusal.Name != "asleep" {
		t.Fatalf("err = %v, want no turn in flight", err)
	}
	if _, err := api.steer(t, "interrupt", "--name", "api"); err != nil {
		t.Fatalf("interrupting a session that runs: %v", err)
	}
}

func picking(t *testing.T, answer func(name, value string) (bool, error), choose func(name, value string) bool) (string, error) {
	t.Helper()
	return run(t, func(messages *clitext.Messages, name func(string) command.Name) command.LeafNode {
		return Pick(name, PickNeeds{
			Messages: messages,
			Language: speaking(i18n.English),
			Answer:   func(_ context.Context, name, value string) (bool, error) { return answer(name, value) },
			Choose:   choose,
		})
	}, i18n.English, "pick", "--name", "revue", "--value", "yes")
}

func unasked(string, string) (bool, error) { return false, nil }

func TestAChoiceAnswersTheRequestBeforeTheSession(t *testing.T) {
	never := func(string, string) bool {
		t.Fatal("the session received a choice that answered a request")
		return false
	}
	reply, err := picking(t, func(name, value string) (bool, error) { return name == "revue" && value == "yes", nil }, never)
	if err != nil || reply == "" {
		t.Fatalf("reply = %q, err = %v, want the choice confirmed", reply, err)
	}
	refusal := errors.New("not yours")
	if _, err := picking(t, func(string, string) (bool, error) { return false, refusal }, never); !errors.Is(err, refusal) {
		t.Fatalf("err = %v, want the refusal of the request", err)
	}
}

func TestAChoiceThatTheSessionDoesNotTakeIsRefused(t *testing.T) {
	if _, err := picking(t, unasked, func(name, value string) bool { return name == "revue" && value == "yes" }); err != nil {
		t.Fatal(err)
	}
	_, err := picking(t, unasked, func(string, string) bool { return false })
	if refusal, ok := errors.AsType[*live.ChoiceRefusedError](err); !ok || refusal.Name != "revue" {
		t.Fatalf("err = %v, want the choice refused by revue", err)
	}
}

func TestContextWritesTheSizesTheBridgeReports(t *testing.T) {
	reported := []contracts.InjectedPart{{Part: contracts.ContextMemory, Tokens: 1200, Items: new(2), Keys: []string{"m1", "m2"}}}
	toBridge, fromBridge := make(chan contracts.Event, 1), make(chan contracts.Event, 1)
	link := bridgelink.New(toBridge, fromBridge)
	if err := link.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	api := steered{session: livetest.Session("api", func(needs *live.Needs) { needs.Link = link })}
	go func() {
		probe := <-toBridge
		fromBridge <- contracts.Event{Body: contracts.ContextSizesEvent{CallID: bridgelink.CallIDOf(probe.Body), Injected: reported}}
	}()
	raw, err := api.steer(t, "context", "--name", "api")
	if err != nil {
		t.Fatal(err)
	}
	var read []contracts.InjectedPart
	if err := json.Unmarshal([]byte(raw), &read); err != nil || len(read) != 1 || read[0].Tokens != 1200 || *read[0].Items != 2 || len(read[0].Keys) != 2 {
		t.Fatalf("answered %q, read as %+v (%v), want %+v", raw, read, err, reported)
	}
}
