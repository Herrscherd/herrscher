package host

import (
	"slices"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

type kindedGatedGateway struct {
	*gatedRecordingGateway

	kind string
}

func (g kindedGatedGateway) Manifest() contracts.Manifest { return contracts.Manifest{Kind: g.kind} }

func kindedGatedSet(kind string, gate chan struct{}) (contracts.GatewaySet, *gatedRecordingGateway) {
	inner := &gatedRecordingGateway{noticeGateway: newNoticeGateway(), gate: gate}
	return contracts.GatewaySet{Gateway: kindedGatedGateway{gatedRecordingGateway: inner, kind: kind}}, inner
}

func roomOf(driver *sessionDriver, kind string) audience.Room {
	rooms := driver.audience.Rooms(audience.Stream)
	return rooms[slices.IndexFunc(rooms, func(room audience.Room) bool { return room.Kind() == kind })]
}

func awaitFlightAt(t *testing.T, driver *sessionDriver, index int) {
	t.Helper()
	awaitWithin(t, func() bool {
		driver.held.mu.Lock()
		defer driver.held.mu.Unlock()
		return driver.held.inFlight[index]
	})
}

func awaitFreeAt(t *testing.T, driver *sessionDriver, index int) {
	t.Helper()
	awaitWithin(t, func() bool {
		driver.held.mu.Lock()
		defer driver.held.mu.Unlock()
		return !driver.held.inFlight[index]
	})
}

func TestRemovingAGatewayKeepsTheLossesAndTheFlightOfTheOthers(t *testing.T) {
	setA, gatewayA := kindedGatedSet("a", openGate())
	blockedGate := make(chan struct{})
	release := sync.OnceFunc(func() { close(blockedGate) })
	t.Cleanup(release)
	setB, gatewayB := kindedGatedSet("b", blockedGate)
	setC, gatewayC := kindedGatedSet("c", openGate())
	driver := gatedDriver(setA, setB, setC)

	blocked := roomOf(driver, "b")
	go driver.emitLoss(t.Context(), blocked, 1)
	awaitFlightAt(t, driver, blocked.Place)

	driver.countUndelivered(roomOf(driver, "c"), 1)
	driver.bind(audience.Following{Gateways: []contracts.GatewaySet{setB, setC}})

	if moved := roomOf(driver, "b"); moved.Place != blocked.Place {
		t.Fatalf("gateway b moved from place %d to %d when a is removed, its flight and losses would follow the wrong gateway", blocked.Place, moved.Place)
	}
	driver.countUndelivered(blocked, 1)
	driver.flushUndelivered(t.Context())

	if got := gatewayC.undeliveredCounts(); len(got) != 1 || got[0] != 1 {
		t.Fatalf("gateway c got undelivered counts %v, want its own [1]", got)
	}
	if got := gatewayB.undeliveredCounts(); len(got) != 0 {
		t.Fatalf("gateway b got undelivered counts %v while its emit is still in flight, want none yet", got)
	}

	release()
	awaitFreeAt(t, driver, blocked.Place)
	driver.flushUndelivered(t.Context())

	if got := gatewayB.undeliveredCounts(); len(got) != 1 || got[0] != 1 {
		t.Fatalf("gateway b got undelivered counts %v once free, want its own [1]", got)
	}
	if peak := gatewayB.peakConcurrency(); peak != 1 {
		t.Fatalf("gateway b took %d emits at once, want one at a time", peak)
	}
	if got := gatewayA.undeliveredCounts(); len(got) != 0 {
		t.Fatalf("removed gateway a got undelivered counts %v, want none", got)
	}
}
