package singleturn_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/singleturn"
)

type scripted struct {
	events []contracts.BackendEvent
	text   string
	block  bool
	seen   func(contracts.Prompt)
}

func (s scripted) Respond(ctx context.Context, prompt contracts.Prompt, onEvent func(contracts.BackendEvent)) (string, error) {
	if s.seen != nil {
		s.seen(prompt)
	}
	if s.block {
		<-ctx.Done()
		return "", ctx.Err()
	}
	for _, event := range s.events {
		onEvent(event)
	}
	return s.text, nil
}

func (s scripted) Close() error { return nil }

func plugin(kind string, build func(contracts.PluginConfig) contracts.Backend) contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: kind},
		Backend: func(_ context.Context, cfg contracts.PluginConfig) (contracts.Backend, error) {
			return build(cfg), nil
		},
	}
}

func asker(plugins ...contracts.Plugin) *singleturn.Asker {
	return singleturn.New(singleturn.Needs{
		Backends: func() []contracts.Plugin { return plugins },
		Getenv:   func(string) string { return "" },
	})
}

func TestAskRefusesWithoutInstalledBackend(t *testing.T) {
	turns := asker()
	if turns.Configured() {
		t.Fatal("Configured() = true without any backend")
	}
	_, err := turns.Ask(t.Context(), singleturn.Turn{Prompt: "x", Timeout: time.Second})
	if !errors.Is(err, singleturn.ErrNoBackend) {
		t.Fatalf("err = %v, want ErrNoBackend", err)
	}
}

func TestAskRunsTheFixtureBackendWithoutSession(t *testing.T) {
	var registry contracts.Registry
	backendfixture.Declare(&registry)
	turns := singleturn.New(singleturn.Needs{
		Backends: registry.Backends,
		Getenv:   func(string) string { return "" },
	})
	answer, err := turns.Ask(t.Context(), singleturn.Turn{Prompt: "x", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if answer.Vendor != backendfixture.Kind {
		t.Fatalf("Vendor = %q, want %q", answer.Vendor, backendfixture.Kind)
	}
}

func TestAskKeepsTheResultAsTheSpendOfTheTurn(t *testing.T) {
	events := []contracts.BackendEvent{
		{Kind: "usage", InTokens: 10, OutTokens: 4},
		{Kind: "result", InTokens: 10, OutTokens: 6, Cost: 0.5, Models: []contracts.ModelUsage{{Model: "opal", In: 10, Out: 6, Cost: 0.5}}},
	}
	turns := asker(plugin("fake", func(contracts.PluginConfig) contracts.Backend {
		return scripted{events: events, text: "soul"}
	}))
	answer, err := turns.Ask(t.Context(), singleturn.Turn{Prompt: "x", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if answer.Text != "soul" || answer.Vendor != "fake" {
		t.Fatalf("answer = %+v", answer)
	}
	if answer.Spent.Tokens != 6 || answer.Spent.TokensIn != 10 || answer.Spent.Cost != 0.5 || len(answer.Spent.Models) != 1 {
		t.Fatalf("Spent = %+v, want the result of the turn", answer.Spent)
	}
}

func TestAskScratchDirectoryIsEmptyDuringTheTurnAndGoneAfter(t *testing.T) {
	var dir string
	turns := asker(plugin("fake", func(cfg contracts.PluginConfig) contracts.Backend {
		dir = cfg.Get("dir")
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			t.Errorf("scratch dir %q: entries %d, err %v", dir, len(entries), err)
		}
		return scripted{text: "soul"}
	}))
	if _, err := turns.Ask(t.Context(), singleturn.Turn{Prompt: "x", Timeout: time.Second, Scratch: true}); err != nil {
		t.Fatal(err)
	}
	if dir == "" {
		t.Fatal("no scratch dir was given to the backend")
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("scratch dir still there: %v", err)
	}
}

func TestAskStopsWhenTheCallerCancels(t *testing.T) {
	turns := asker(plugin("fake", func(contracts.PluginConfig) contracts.Backend {
		return scripted{block: true}
	}))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := turns.Ask(ctx, singleturn.Turn{Prompt: "x", Timeout: time.Minute})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestAskStopsAtItsTimeout(t *testing.T) {
	turns := asker(plugin("fake", func(contracts.PluginConfig) contracts.Backend {
		return scripted{block: true}
	}))
	_, err := turns.Ask(t.Context(), singleturn.Turn{Prompt: "x", Timeout: time.Millisecond})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
}
