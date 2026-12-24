package cli

import contracts "github.com/Herrscherd/herrscher-contracts"

// AccessRefusedError tells a caller that their rights stop here, with Reason in their language, and keeps what refused them as Cause.
type AccessRefusedError struct {
	Reason string
	Cause  error
}

func (e *AccessRefusedError) Error() string { return e.Reason }

func (e *AccessRefusedError) Unwrap() []error {
	return []error{contracts.AccessRefused(e.Reason), e.Cause}
}
