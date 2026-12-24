package clitext

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/internal/redact"
)

// PayloadProblem maps a JSON payload that failed to decode to the operator message of its category, with the byte offset it broke at.
func PayloadProblem(err error) (Key, Params, bool) {
	payloadErr, ok := errors.AsType[*redact.PayloadDecodeError](err)
	if !ok {
		return "", nil, false
	}
	switch payloadErr.Category {
	case redact.PayloadSyntax:
		return HostErrPayloadSyntax, Params{ParamOffset: payloadErr.Offset}, true
	case redact.PayloadType:
		return HostErrPayloadType, Params{ParamOffset: payloadErr.Offset}, true
	case redact.PayloadRead:
		return HostErrPayloadRead, nil, true
	case redact.PayloadOther:
		return HostErrPayloadOther, nil, true
	default:
		return "", nil, false
	}
}
