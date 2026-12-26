package budget

import (
	"fmt"
	"strconv"
)

// SaveError reports that the budget of Session could not be recorded.
type SaveError struct {
	Session string
	Cause   error
}

func (e *SaveError) Error() string {
	return fmt.Sprintf("record the budget of session %q: %v", e.Session, e.Cause)
}

func (e *SaveError) Unwrap() error {
	return e.Cause
}

// AboveParentError reports a cap asked for Session above the one its parent lives under.
type AboveParentError struct {
	Session string
	Parent  string
	Cap     Cap
	Ceiling float64
}

func (e *AboveParentError) Error() string {
	return fmt.Sprintf("%s of session %q goes above %s, the cap of its parent %q",
		e.Cap, e.Session, strconv.FormatFloat(e.Ceiling, 'f', -1, 64), e.Parent)
}
