// Package roster tells which sessions are recorded, and names the one that is not.
package roster

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// NotFoundError reports that no session is recorded under Name.
type NotFoundError struct {
	Name string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("no session named %q", e.Name)
}

// Notice returns the notice that renders NotFoundError in the caller's language.
func (e *NotFoundError) Notice() contracts.Notice {
	return clitext.NamedNotice(contracts.CodeSessionNotFound, e.Name)
}
