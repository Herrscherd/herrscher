package memory

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrUnknownKind refuses to record a node whose kind is not one of a memory.
	ErrUnknownKind = errors.New("unknown memory kind")
	// ErrForgetUnsupported refuses to forget a memory whose backend cannot delete.
	ErrForgetUnsupported = localized.NewSentinel(clitext.HostFaultMemoryForgetUnsupported, "memory backend does not support forget")
	// ErrRecallsNotCleared says that a memory is forgotten and its recall count is not.
	ErrRecallsNotCleared = localized.NewSentinel(clitext.HostFaultMemoryRecallsNotCleared, "the memory is forgotten but its recall count could not be cleared: see the log")
	// ErrNoMemory says that no memory lies under the key asked for, which includes a node that is not a memory.
	ErrNoMemory = localized.NewSentinel(clitext.MemoryNotFound, "no memory under this key")
)
