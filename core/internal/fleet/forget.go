package fleet

import (
	"os"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

// Forget drops the host called name and its known_hosts file. It refuses while sessions are placed on the host.
func (d *Desk) Forget(name string) error {
	host, err := d.find(name)
	if err != nil {
		return err
	}
	if carried := d.hosts.SessionsPlacedOn(name); len(carried) > 0 {
		return &CarriesError{Name: name, Sessions: carried}
	}
	if _, err := d.hosts.RemoveHost(name); err != nil {
		return err
	}
	if host.KnownHosts != "" {
		obs.LogCleanup(os.Remove(host.KnownHosts))
	}
	return nil
}
