package connectors

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/vault"
)

// Caller is who runs an operation; the zero Caller is nobody and is refused.
type Caller struct {
	operator    bool
	Session     string
	Incarnation string
	Agent       string
	Worktree    string
}

// Operator is the caller the operator runs as, admitted on every covering instance.
func Operator() Caller { return Caller{operator: true} }

func (c Caller) isOperator() bool { return c.operator }

// Service runs the operations of one connector on its catalogue, checking
// access and journaling each one.
type Service struct {
	catalog     Catalog
	connector   *contracts.Connector
	protected   []string
	directory   Directory
	usage       *usageCache
	oauth       *oauthTokens
	gates       *syncGates
	posted      *postedNotices
	proposals   *proposalLedger
	agenda      Agenda
	forgetBound time.Duration
	families    []*contracts.Connector
}

// NewService binds a catalogue to the connector whose operations it runs.
func NewService(catalog Catalog, connector *contracts.Connector) Service {
	return Service{catalog: catalog, connector: connector, usage: newUsageCache(), oauth: newOAuthTokens(connector, oauthflow.VaultStore{Dir: vault.DefaultDir()}, nil), gates: newSyncGates(), posted: newPostedNotices(catalog.Dir()), proposals: newProposalLedger(catalog.Dir()), forgetBound: removeFinishTimeout}
}

// Protecting is the service with names, first path segments of a worktree,
// that a session never writes to or sends from. .git, at any depth, always is.
func (s Service) Protecting(names []string) Service {
	s.protected = append([]string(nil), names...)
	return s
}

// Tracking is the service with the sessions the daemon holds. Only a service
// that knows them prunes the journal, never their files, and counts the
// journal of each delegation tree against TreeQuotaBytes.
func (s Service) Tracking(directory Directory) Service {
	s.directory = directory
	return s
}

// Catalog is the catalogue the service runs on.
func (s Service) Catalog() Catalog { return s.catalog }

// Connector is the connector whose operations the service runs.
func (s Service) Connector() *contracts.Connector { return s.connector }

// Visible lists the instances the caller holds at least read access on. The
// operator sees every instance and every access, a session its own access alone.
func (s Service) Visible(ctx context.Context, caller Caller) ([]Listing, error) {
	all, err := s.catalog.Load()
	if err != nil {
		return nil, err
	}
	visible := make([]Listing, 0, len(all))
	for index := range all {
		instance := &all[index]
		listing := Listing{Name: instance.Name, Kind: instance.Kind, Folders: instance.Folders}
		if caller.isOperator() {
			listing.Default, listing.Agents = instance.Default, instance.Agents
		} else {
			held := instance.AccessOf(caller.Agent)
			if !held.Allows(AccessRead) {
				continue
			}
			listing.Default = held
		}
		listing.NeedsReconnect, listing.TokensUnreadable = s.tokenState(ctx, instance)
		visible = append(visible, listing)
	}
	return visible, nil
}
