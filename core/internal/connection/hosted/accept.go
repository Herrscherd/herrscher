package hosted

import (
	"errors"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
)

// Ground is where the families are to live: Dir holds their files beside those of Neighbours, and Reserved are the words none can take.
type Ground struct {
	Dir        string
	Neighbours []string
	Reserved   []string
}

// Accept keeps the connectors the daemon can run on ground: each declaration is valid, and its family is free. It logs each connector it leaves out and hands it to refused.
func Accept(declared []*contracts.Connector, ground Ground, refused func(family string, err error)) []*contracts.Connector {
	accepted := make([]*contracts.Connector, 0, len(declared))
	taken := make([]string, 0, len(declared))
	for _, connector := range declared {
		family := connector.Family()
		if err := ground.check(connector, taken); err != nil {
			slog.Warn("a connector plugin was refused", "family", family, "err", err)
			refused(family, err)
			continue
		}
		accepted = append(accepted, connector)
		taken = append(taken, family)
	}
	return accepted
}

func (g Ground) check(connector *contracts.Connector, taken []string) error {
	if err := connector.Validate(); err != nil {
		return err
	}
	if err := contracts.ValidateFamily(connector.Family(), g.Reserved, taken); err != nil {
		return err
	}
	if err := connectors.CheckFamilyFiles(connector.Family()); err != nil {
		return err
	}
	return connectors.CheckFamilyDir(g.Dir, connector.Family(), g.Neighbours)
}

type refusal struct {
	cause error
	key   clitext.Key
}

func refusals() []refusal {
	return []refusal{
		{contracts.ErrMissingResource, clitext.HostWarnRefusedConnector},
		{contracts.ErrInvalidConnectorWord, clitext.HostWarnConnectorWord},
		{contracts.ErrReservedFamily, clitext.HostWarnConnectorReserved},
		{contracts.ErrFamilyTaken, clitext.HostWarnConnectorTaken},
		{connectors.ErrFamilyFile, clitext.HostWarnConnectorFile},
		{connectors.ErrFamilyDir, clitext.HostWarnConnectorDir},
	}
}

// RefusalKey is the text that tells the operator why Accept left a connector out.
func RefusalKey(err error) clitext.Key {
	for _, known := range refusals() {
		if errors.Is(err, known.cause) {
			return known.key
		}
	}
	return clitext.HostWarnConnectorDeclared
}
