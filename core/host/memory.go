package host

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory/recallfile"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// BuildFirstMemoryWithManifest builds the first registered memory plugin from its resolved config and returns it with its manifest. The caller closes the memory.
func BuildFirstMemoryWithManifest(ctx context.Context, messages *clitext.Messages) (contracts.Memory, contracts.Manifest, error) {
	memories := contracts.Default.Memories()
	for idx := range memories {
		plugin := memories[idx]
		if plugin.Memory == nil {
			continue
		}
		cfg, err := contracts.Resolve(plugin.Manifest.Config, os.Getenv)
		if err != nil {
			return nil, contracts.Manifest{}, messages.CausedFailure(i18n.English, err, clitext.MemoryWrap, nil)
		}
		mem, err := plugin.Memory(ctx, cfg)
		if err != nil {
			return nil, contracts.Manifest{}, messages.CausedFailure(i18n.English, err, clitext.MemoryWrap, nil)
		}
		return mem, plugin.Manifest, nil
	}
	return nil, contracts.Manifest{}, errNoMemoryPlugin
}

func buildFirstMemory(ctx context.Context, messages *clitext.Messages) (contracts.Memory, error) {
	m, _, err := BuildFirstMemoryWithManifest(ctx, messages)
	return m, err
}

func openMemoryRecalls(statePath string, log *slog.Logger) *memory.Recalls {
	return memory.New(recallNeeds(recallfile.Beside(statePath), log))
}

func recallNeeds(ledger recallfile.File, log *slog.Logger) memory.Needs {
	return memory.Needs{Ledger: ledger, Now: time.Now, Log: log.With("path", ledger.Path())}
}
