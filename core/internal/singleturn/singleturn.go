// Package singleturn runs one turn of an installed backend with no session, no tool and no record of its own, and reports what the turn spent.
package singleturn

import (
	"context"
	"errors"
	"os"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const (
	kindUsage     = "usage"
	kindResult    = "result"
	settingDir    = "dir"
	scratchPrefix = "herrscher-turn-"
)

// ErrNoBackend reports that no installed backend can run a turn.
var ErrNoBackend = errors.New("singleturn: no backend is installed")

// Needs is what a turn runs with. Backends lists the installed plugins and Getenv reads the settings they resolve from.
type Needs struct {
	Backends func() []contracts.Plugin
	Getenv   func(name string) string
}

// Asker runs turns on the first installed backend.
type Asker struct {
	needs Needs
}

// New returns an asker.
func New(needs Needs) *Asker {
	return &Asker{needs: needs}
}

// Configured reports whether a backend can run a turn.
func (a *Asker) Configured() bool {
	_, ok := a.plugin()
	return ok
}

func (a *Asker) plugin() (contracts.Plugin, bool) {
	plugins := a.needs.Backends()
	for index := range plugins {
		if plugins[index].Backend != nil {
			return plugins[index], true
		}
	}
	return contracts.Plugin{}, false
}

// Turn is one prompt. Timeout bounds the turn. Scratch runs it in an empty temporary directory, removed after the turn, when the backend takes a directory setting.
type Turn struct {
	Prompt  string
	Timeout time.Duration
	Scratch bool
}

// Answer is the text a turn returned, the vendor that ran it, and what it spent. Spent is set even when the turn fails after spending.
type Answer struct {
	Vendor string
	Text   string
	Spent  contracts.Event
}

// Ask runs one turn. It returns ErrNoBackend when no backend is installed.
func (a *Asker) Ask(ctx context.Context, turn Turn) (Answer, error) {
	plugin, ok := a.plugin()
	if !ok {
		return Answer{}, ErrNoBackend
	}
	answer := Answer{Vendor: plugin.Manifest.Kind}
	ctx, cancel := context.WithTimeout(ctx, turn.Timeout)
	defer cancel()
	cfg, err := contracts.Resolve(plugin.Manifest.Config, a.needs.Getenv)
	if err != nil {
		return answer, err
	}
	cleanup, err := scratch(turn, &cfg)
	defer cleanup()
	if err != nil {
		return answer, err
	}
	backend, err := plugin.Backend(ctx, cfg)
	if err != nil {
		return answer, err
	}
	defer func() { obs.LogCleanup(backend.Close()) }()
	var spent contracts.Event
	text, err := backend.Respond(ctx, contracts.Prompt{Content: turn.Prompt}, func(event contracts.BackendEvent) {
		absorb(&spent, event)
	})
	answer.Text = text
	answer.Spent = spent
	return answer, err
}

func absorb(spent *contracts.Event, event contracts.BackendEvent) {
	switch event.Kind {
	case kindUsage:
		spent.Tokens += event.OutTokens
		setInputSide(spent, event)
	case kindResult:
		if event.OutTokens > 0 {
			spent.Tokens = event.OutTokens
		}
		setInputSide(spent, event)
		if event.Cost > 0 {
			spent.Cost = event.Cost
		}
		if len(event.Models) > 0 {
			spent.Models = event.Models
		}
	}
}

func setInputSide(spent *contracts.Event, event contracts.BackendEvent) {
	if event.InTokens > 0 {
		spent.TokensIn = event.InTokens
	}
	if event.CacheRead > 0 {
		spent.CacheRead = event.CacheRead
	}
	if event.CacheCreate > 0 {
		spent.CacheCreate = event.CacheCreate
	}
}

func scratch(turn Turn, cfg *contracts.PluginConfig) (func(), error) {
	if !turn.Scratch {
		return func() {}, nil
	}
	dir, err := os.MkdirTemp("", scratchPrefix)
	if err != nil {
		return func() {}, err
	}
	if cfg.Settings == nil {
		cfg.Settings = make(map[string]string)
	}
	cfg.Settings[settingDir] = dir
	return func() { obs.LogCleanup(os.RemoveAll(dir)) }, nil
}
