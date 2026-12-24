package mcpregistry

import "context"

// Remove drops the server from the registry and erases what the vault holds for it. It also erases the values left behind by a server that is no longer registered.
func (r *Registry) Remove(ctx context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	registered, err := r.needs.Store.RemoveMCPServer(name)
	if err != nil {
		return err
	}
	erased, err := forgetServer(ctx, r.needs.Keeper.Dir, name)
	if err != nil {
		return refuseFor(err, RefusedForget, name)
	}
	if !registered && erased == 0 {
		return unknownServer(name)
	}
	return nil
}
