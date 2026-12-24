package memorycmd

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrLocateUnsupported refuses to locate a memory whose backend cannot say where it lies.
var ErrLocateUnsupported = localized.NewSentinel(clitext.HostFaultMemoryLocateUnsupported, "memory backend does not support locate")

const unknownEntity = "memory kind"

func (c commands) unknownKind(kind string) error {
	return clitext.Refuse(c.Messages, clitext.Refusal{
		Key:    clitext.MemoryUnknownKind,
		Params: clitext.Printable(clitext.Params{clitext.ParamKind: kind}),
		Notice: contracts.Notice{Code: contracts.CodeEntityUnknown, Args: []contracts.Arg{contracts.Text("Kind", unknownEntity), contracts.Text(clitext.ParamName, kind)}},
	})
}
