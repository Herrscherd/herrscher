package connectors

import (
	"context"
	"errors"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
)

type peers struct {
	from     Service
	settings contracts.PluginConfig
}

func (s Service) peerResolver(settings contracts.PluginConfig) peers {
	return peers{from: s, settings: settings}
}

func (p peers) Peer(ctx context.Context, name contracts.ConnectorName) (any, error) {
	declared, err := p.from.connector.DeclaredPeers(p.settings)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(declared, name) {
		return nil, &connector.PeerNotPermittedError{Peer: name}
	}
	peer, instance, err := p.from.findPeer(name)
	if err != nil {
		return nil, err
	}
	config, secrets, err := peer.inputsOf(instance)
	if err != nil {
		return nil, err
	}
	return peer.connector.Peer(ctx, config, secrets)
}

// WithPeerFamilies is the service that resolves its peers among the connectors given, in order: the first family holding the name answers.
func (s Service) WithPeerFamilies(families []*connector.Connector) Service {
	s.families = append([]*connector.Connector(nil), families...)
	return s
}

// CheckPeers refuses settings whose connector declares an instance the catalogues do not hold.
func (s Service) CheckPeers(settings contracts.PluginConfig) error {
	declared, err := s.connector.DeclaredPeers(settings)
	if err != nil {
		return err
	}
	for _, name := range declared {
		if _, _, err := s.findPeer(name); err != nil {
			return err
		}
	}
	return nil
}

func (s Service) findPeer(name contracts.ConnectorName) (Service, Instance, error) {
	for _, family := range s.families {
		catalog := Open(s.catalog.vaultDir, family.Family())
		instance, err := catalog.Find(name.String())
		var missing *NotFoundError
		if errors.As(err, &missing) {
			continue
		}
		if err != nil {
			return Service{}, Instance{}, err
		}
		return NewService(catalog, family).WithPeerFamilies(s.families), instance, nil
	}
	return Service{}, Instance{}, &connector.PeerAbsentError{Peer: name}
}
