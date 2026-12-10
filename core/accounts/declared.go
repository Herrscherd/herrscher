package accounts

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/declaration"
)

func requireProfileHome(backend string) error {
	decl, ok := declaration.Of(backend)
	if !ok || decl.Home.Env == "" {
		return fmt.Errorf("backend %q: %w", backend, contracts.ErrNoProfileHome)
	}
	return nil
}
