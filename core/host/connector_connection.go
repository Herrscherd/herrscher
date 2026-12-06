package host

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const connectorSource = "connector"

func connectorConnectionID(family, instance string) string {
	return family + ":" + instance
}

func (v *connectorVerbs) withConnection(instance connectors.Instance, add func() error) error {
	connection := state.Connection{
		ID:     connectorConnectionID(v.family, instance.Name),
		Type:   v.family,
		Owner:  state.LocalPersonID,
		Source: connectorSource,
	}
	if err := v.store.AddConnection(connection); err != nil {
		return err
	}
	if err := add(); err != nil {
		_, rollbackErr := v.store.RemoveConnection(connection.ID)
		return errors.Join(err, rollbackErr)
	}
	return nil
}
