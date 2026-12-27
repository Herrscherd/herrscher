package approvalview

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	flagGiven    = "true"
	paramID      = "id"
	paramSession = "session"
	paramAlways  = "always"
)

var (
	// ErrRequestMissing refuses an answer that names no request.
	ErrRequestMissing = localized.NewSentinel(clitext.HostFaultRequestNameMissing, "name a request (see `approve list`)")
	// ErrScopeConflict refuses an answer that is given for a session and for good at once.
	ErrScopeConflict = localized.NewSentinel(clitext.HostFaultScopeConflict, "--session and --always are two scopes: pick one")
)

// AllowOperands reads the request an `approve allow` names, and how far its answer reaches.
func AllowOperands(input contracts.Input) (string, approvaldesk.Scope, error) {
	operands := append([]string{}, input.Rest...)
	if requestID := input.Get(paramID); requestID != "" {
		operands = append([]string{requestID}, operands...)
	}
	var scopes []approvaldesk.Scope
	for _, flag := range []struct {
		name  string
		scope approvaldesk.Scope
	}{{paramSession, approvaldesk.ForSession}, {paramAlways, approvaldesk.Always}} {
		value := input.Get(flag.name)
		if value == "" {
			continue
		}
		scopes = append(scopes, flag.scope)
		if value != flagGiven {
			operands = append(operands, value)
		}
	}
	if len(scopes) > 1 {
		return "", 0, ErrScopeConflict
	}
	if len(operands) == 0 {
		return "", 0, ErrRequestMissing
	}
	scope := approvaldesk.Once
	if len(scopes) == 1 {
		scope = scopes[0]
	}
	return operands[0], scope, nil
}
