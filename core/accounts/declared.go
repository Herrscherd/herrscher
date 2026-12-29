package accounts

import (
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/declaration"
)

func requireProfileHome(vendor string) error {
	decl, ok := declaration.Of(vendor)
	if !ok || decl.Home.Env == "" {
		return fmt.Errorf("backend %q: %w", vendor, backend.ErrNoProfileHome)
	}
	return nil
}
