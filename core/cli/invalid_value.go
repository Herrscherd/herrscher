package cli

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// InvalidValueError reports a command argument whose value is malformed or out of range.
type InvalidValueError struct {
	Field string
	Value string
	Hint  string
}

func (e *InvalidValueError) Error() string {
	if e.Hint == "" {
		return fmt.Sprintf("invalid %s %q", e.Field, e.Value)
	}
	return fmt.Sprintf("invalid %s %q: %s", e.Field, e.Value, e.Hint)
}

// Notice returns the notice that renders InvalidValueError in the caller's language.
func (e *InvalidValueError) Notice() contracts.Notice {
	args := []contracts.Arg{contracts.Text("Field", e.Field), contracts.Text("Value", e.Value)}
	if e.Hint == "" {
		return contracts.Notice{Code: contracts.CodeInvalidValue, Args: args}
	}
	return contracts.Notice{Code: contracts.CodeInvalidValueHint, Args: append(args, contracts.Text("Hint", e.Hint))}
}
