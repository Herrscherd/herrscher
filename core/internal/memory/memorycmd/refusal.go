package memorycmd

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrLocateUnsupported refuses to locate a memory whose backend cannot say where it lies.
	ErrLocateUnsupported = localized.NewSentinel(clitext.HostFaultMemoryLocateUnsupported, "memory backend does not support locate")
	// ErrForgetUnsupported refuses to forget a memory whose backend cannot delete.
	ErrForgetUnsupported = localized.NewSentinel(clitext.HostFaultMemoryForgetUnsupported, "memory backend does not support forget")
	// ErrRecallsNotCleared says that a memory is forgotten and its recall count is not.
	ErrRecallsNotCleared = localized.NewSentinel(clitext.HostFaultMemoryRecallsNotCleared, "the memory is forgotten but its recall count could not be cleared: see the log")
)

const unknownEntity = "memory kind"

func (c commands) unknownKind(kind string) error {
	return clitext.Refuse(c.Messages, clitext.Refusal{
		Key:    clitext.MemoryUnknownKind,
		Params: clitext.Printable(clitext.Params{clitext.ParamKind: kind}),
		Notice: contracts.Notice{Code: contracts.CodeEntityUnknown, Args: []contracts.Arg{contracts.Text("Kind", unknownEntity), contracts.Text(clitext.ParamName, kind)}},
	})
}
