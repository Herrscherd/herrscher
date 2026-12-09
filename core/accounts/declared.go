package accounts

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendkind"
)

func requireProfileHome(backend string) error {
	declaration, ok := backendkind.Declaration(backend)
	if !ok || declaration.Home.Env == "" {
		return fmt.Errorf("backend %q: %w", backend, contracts.ErrNoProfileHome)
	}
	return nil
}
