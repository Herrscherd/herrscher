package host

import (
	"cmp"
	"io"

	"github.com/Herrscherd/herrscher/core/internal/session/live"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func testDriver(needs driverNeeds) *live.Session {
	needs.link = cmp.Or(needs.link, bridgelink.New(nil, nil))
	needs.messages = cmp.Or(needs.messages, clitext.NewMessages())
	needs.log = cmp.Or(needs.log, discardLogger())
	needs.files = cmp.Or(needs.files, outfiles.NewBox(outfiles.Needs{Log: discardLogger()}))
	needs.policy = cmp.Or(needs.policy, &compaction.Policy{})
	needs.persists = cmp.Or(needs.persists, newPersistWrites())
	if needs.warnings == nil {
		needs.warnings = io.Discard
	}
	if needs.percent == nil {
		needs.percent = neverCompacted
	}
	return newDriver(needs)
}

func followedBy(gateways ...contracts.GatewaySet) audience.Following {
	return audience.Following{Gateways: gateways}
}

func chatHeldToAgreements(gateways ...contracts.GatewaySet) audience.Following {
	return audience.Following{Gateways: gateways, Levels: map[string]string{"chat": audience.LevelAgreements}}
}

func roomAt(place int, gateway contracts.Gateway) audience.Room {
	return audience.Room{GatewaySet: contracts.GatewaySet{Gateway: gateway}, Place: place}
}

func roomsOf(driver *live.Session) []contracts.GatewaySet {
	rooms := driver.Audience.Rooms(audience.Agreement)
	sets := make([]contracts.GatewaySet, 0, len(rooms))
	for _, room := range rooms {
		sets = append(sets, room.GatewaySet)
	}
	return sets
}

func tableOf(drivers ...*live.Session) *sessionTable {
	table := &sessionTable{}
	for _, driver := range drivers {
		table.Register(driver)
	}
	return table
}

func seedSink(sess state.Session, runtime oneShotSeedRuntime) (sessionSink, *seedGate) {
	gate := newSeedGate(runtime.messages, sess.Name, runtime.warnings, runtime.languageOf(sess))
	return runtime.sinkThrough(gate, sess), gate
}

func seedDriver(sess state.Session, runtime oneShotSeedRuntime) (*live.Session, *seedGate) {
	gate := newSeedGate(runtime.messages, sess.Name, runtime.warnings, runtime.languageOf(sess))
	return testDriver(driverNeeds{
		name:     sess.Name,
		operator: fixedLanguageSource(i18n.English),
		messages: runtime.messages,
		persists: runtime.persists,
		publish:  runtime.publisherThrough(gate, sess),
		sink:     runtime.sinkThrough(gate, sess),
	}), gate
}
