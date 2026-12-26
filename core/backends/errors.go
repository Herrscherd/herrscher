package backends

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// The refusals of a choice that cannot be made.
var (
	ErrNone          = localized.NewSentinel(clitext.HostFaultNoBackendPlugin, "no backend plugin registered")
	ErrUnset         = localized.NewSentinel(clitext.HostFaultDefaultBackendUnset, "several backends are registered and none is chosen: set HERRSCHER_BACKEND to one of them")
	ErrModelRequired = localized.NewSentinel(clitext.HostFaultGatewayOnlyNoModel, "the gateway-only route policy forbids a spawn with no model: it would run on this machine's own vendor login")
)

// UnknownError reports a backend that is not installed.
type UnknownError struct {
	Name string
}

func (e *UnknownError) Error() string {
	return fmt.Sprintf("unknown backend %q", e.Name)
}

// Notice returns the notice that renders UnknownError in the caller's language.
func (e *UnknownError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeEntityUnknown, Args: []contracts.Arg{contracts.Text("Kind", "backend"), contracts.Text("Name", e.Name)}}
}
