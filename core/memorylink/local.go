package memorylink

import (
	"context"
	"io"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrNoPlugin reports that no memory plugin is registered.
var ErrNoPlugin = localized.NewSentinel(clitext.HostFaultNoMemoryPlugin, "memory: no memory plugin registered")

// Local is the memory each borrower opens in this process and closes when it is done.
type Local struct {
	messages *clitext.Messages
}

// NewLocal returns the memory of this process, whose failures are told through messages.
func NewLocal(messages *clitext.Messages) Local { return Local{messages: messages} }

// Borrow opens the first registered memory plugin.
func (l Local) Borrow(ctx context.Context) (memory.Memory, io.Closer, error) {
	mem, _, err := BuildFirst(ctx, l.messages)
	if err != nil {
		return nil, nil, err
	}
	return mem, mem, nil
}

// Explain returns cause as it is.
func (Local) Explain(cause error) error { return cause }

// BuildFirst builds the first registered memory plugin from its resolved config and returns it with its manifest. The caller closes the memory.
func BuildFirst(ctx context.Context, messages *clitext.Messages) (memory.Memory, contracts.Manifest, error) {
	memories := plugin.Default.Memories()
	for idx := range memories {
		declared := memories[idx]
		if declared.Memory == nil {
			continue
		}
		cfg, err := plugin.Resolve(declared.Manifest.Config, os.Getenv)
		if err != nil {
			return nil, contracts.Manifest{}, messages.CausedFailure(i18n.English, err, clitext.MemoryWrap, nil)
		}
		mem, err := declared.Memory(ctx, cfg)
		if err != nil {
			return nil, contracts.Manifest{}, messages.CausedFailure(i18n.English, err, clitext.MemoryWrap, nil)
		}
		return mem, declared.Manifest, nil
	}
	return nil, contracts.Manifest{}, ErrNoPlugin
}
