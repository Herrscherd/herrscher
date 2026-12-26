package launchenv

import (
	"fmt"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// The refusals of the token of a connection.
var (
	ErrTokenExhausted = localized.NewSentinel(clitext.HostFaultAuthExhausted, "herrscher: the token of this connection has no quota left in its current window: wait for the window to reset or make another connection the default")
	ErrTokenRefused   = localized.NewSentinel(clitext.HostFaultAuthRefused, "herrscher: the backend refused the token of this connection, which has expired or was revoked: recreate it with the setup command of the backend, then add it again with `herrscher connection add <connection> --token`")
	ErrRawTokenLevel  = localized.NewSentinel(clitext.HostFaultConnectionRawLevel, "herrscher: this connection hands its raw token only to its owner or an admin share: the key proxy does not run, or the backend declares no upstream and gateway it could narrow")
)

// NotRedirectableError reports a gateway model whose backend does not declare how to reach a gateway.
type NotRedirectableError struct {
	Model   string
	Backend string
}

func (e *NotRedirectableError) Error() string {
	return fmt.Sprintf("model %q is routed through the gateway but backend %q cannot be redirected", e.Model, e.Backend)
}
