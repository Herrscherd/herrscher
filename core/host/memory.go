package host

import (
	"context"
	"os"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// BuildFirstMemoryWithManifest builds the first registered memory plugin from
// its resolved config, returning it with its manifest for announcement. It is
// the single source both the CLI verbs (via BuildFirstMemory) and the
// plugin-host (via firstMemory) build memory through.
func BuildFirstMemoryWithManifest(ctx context.Context, owner *clitext.Messages) (contracts.Memory, contracts.Manifest, error) {
	return buildFirstMemoryWithManifest(ctx, owner)
}

func buildFirstMemoryWithManifest(ctx context.Context, messages *clitext.Messages) (contracts.Memory, contracts.Manifest, error) {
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

// BuildFirstMemory builds the first registered memory plugin without its
// manifest, the form the CLI verbs need. The caller closes the memory.
func BuildFirstMemory(ctx context.Context, owner *clitext.Messages) (contracts.Memory, error) {
	return buildFirstMemory(ctx, owner)
}

func buildFirstMemory(ctx context.Context, messages *clitext.Messages) (contracts.Memory, error) {
	m, _, err := buildFirstMemoryWithManifest(ctx, messages)
	return m, err
}
