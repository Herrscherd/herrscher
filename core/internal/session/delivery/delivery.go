// Package delivery carries the notices and events of a session to its
// followers: it keeps them back during the quiet hours, bounds what waits, and
// tells each follower how many texts it did not get.
package delivery

import (
	"context"
	"log/slog"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

// NoticeWait is how long a gateway is given to show one notice.
const NoticeWait = 10 * time.Second

const (
	queueCapacity = 32
	releaseWait   = 10 * time.Second
	keySession    = "session"
	keyEvent      = "event"
	keyCode       = "code"
	keyGateway    = "gateway"
	keyCount      = "count"
	keyErr        = "err"
)

// Quiet is the quiet hours of the operator.
type Quiet interface {
	Holds(notice contracts.Notice, agreement bool) bool
	HoldsEvent(event contracts.Event) bool
	Arm(release func())
}

// Needs is what the delivery of a session asks of its host. Language is the
// language the session speaks, zero when none is chosen; Spoken always names
// one. Stamp marks an event with the session and the turn it belongs to.
type Needs struct {
	Session  string
	Audience *audience.Audience
	Quiet    Quiet
	Stamp    func(event contracts.Event) contracts.Event
	Routing  func() noticeroute.Policy
	PlaceOf  func(surface string) noticeroute.Place
	Origin   func() noticeroute.Origin
	Language func() i18n.Language
	Spoken   func() i18n.Language
	After    func(delay time.Duration) <-chan time.Time
	Log      *slog.Logger
}

// Delivery is the way out of one session. It is safe for concurrent use.
type Delivery struct {
	needs             Needs
	log               *slog.Logger
	notices           chan noticeDelivery
	relays            chan Relay
	undeliveredSignal chan struct{}
	done              chan struct{}
	lifetime          sync.Once
	releases          sync.WaitGroup

	mu          sync.Mutex
	held        []heldItem
	armed       bool
	stopped     bool
	closed      bool
	lost        tally
	cut         tally
	undelivered tally
	stranded    int
	inFlight    map[int]bool
}

// New returns the delivery of a session. Nothing goes out of its queues before
// Start.
func New(needs Needs) *Delivery {
	return &Delivery{
		needs:             needs,
		log:               needs.Log.With(keySession, needs.Session),
		notices:           make(chan noticeDelivery, queueCapacity),
		relays:            make(chan Relay, queueCapacity),
		undeliveredSignal: make(chan struct{}, 1),
		done:              make(chan struct{}),
		lost:              make(tally),
		cut:               make(tally),
		undelivered:       make(tally),
		inFlight:          make(map[int]bool),
	}
}

// Policy returns the notice routes in force now: every notice goes out when none is set.
func (d *Delivery) Policy() noticeroute.Policy {
	if d.needs.Routing == nil {
		return noticeroute.Policy{}
	}
	return d.needs.Routing()
}

// Start sends the queued notices and the reports of what was not delivered
// until ctx ends. Stop must follow.
func (d *Delivery) Start(ctx context.Context) {
	d.liveUntil(ctx)
	d.goRelease(func() { d.deliverNotices(ctx) })
	d.goRelease(func() { d.reportUndelivered(ctx) })
}

// Stop waits for what is on its way, then tells each follower how many texts
// it will not get. The context given to Start must be over.
func (d *Delivery) Stop(ctx context.Context) {
	d.mu.Lock()
	d.stopped = true
	d.mu.Unlock()
	d.releases.Wait()
	d.mu.Lock()
	d.closed = true
	d.mu.Unlock()
	d.countUnread()
	d.logRefused(d.sendReports(ctx, d.finalReports()))
}

// Emit shows an event to one follower now. An event for a follower that left
// is counted, and told to the first one still there.
func (d *Delivery) Emit(ctx context.Context, room audience.Room, event contracts.Event) {
	if !d.Admits(room, event) {
		d.log.Debug("event cut by the notice routes for this gateway", keyEvent, event.Body.Type(), keyGateway, room.Kind())
		return
	}
	d.emitAdmitted(ctx, room, event)
}

// Admits reports whether an event goes to a follower now, under the routes and the cuts in force and the origin of the message being answered.
func (d *Delivery) Admits(room audience.Room, event contracts.Event) bool {
	return d.needs.Audience.Open(room.Kind()) && d.admitsBody(room.Kind(), event.Body)
}

// PlaceOf returns the salon of the gateway surface for the project of this session.
func (d *Delivery) PlaceOf(surface string) noticeroute.Place {
	if d.needs.PlaceOf == nil {
		return noticeroute.Place{Surface: surface}
	}
	return d.needs.PlaceOf(surface)
}

func (d *Delivery) origin() noticeroute.Origin {
	if d.needs.Origin == nil {
		return noticeroute.Origin{}
	}
	return d.needs.Origin()
}

func (d *Delivery) admitsBody(surface string, body contracts.EventBody) bool {
	policy := d.Policy()
	return policy.AdmitsBody(body, d.placeIn(policy, surface), d.origin())
}

func (d *Delivery) placeIn(policy noticeroute.Policy, surface string) noticeroute.Place {
	if !policy.Cuts() {
		return noticeroute.Place{Surface: surface}
	}
	return d.PlaceOf(surface)
}

func (d *Delivery) emitAdmitted(ctx context.Context, room audience.Room, event contracts.Event) {
	d.emitStamped(ctx, room, d.needs.Stamp(event))
}

func (d *Delivery) emitStamped(ctx context.Context, room audience.Room, event contracts.Event) {
	if d.needs.Audience.Emit(ctx, room, event) {
		return
	}
	d.log.Warn("event for a gateway no longer followed not sent", keyGateway, room.Kind(), keyEvent, event.Body.Type())
	d.countReleasedDrop(lostTexts(event))
}

func (d *Delivery) liveUntil(ctx context.Context) {
	d.lifetime.Do(func() {
		context.AfterFunc(ctx, func() { close(d.done) })
	})
}

func (d *Delivery) goRelease(run func()) {
	d.releases.Go(run)
}

func (d *Delivery) countUnread() {
	for {
		select {
		case relay := <-d.relays:
			d.recordCut(relay.room, relay.unread())
		case delivery := <-d.notices:
			d.recordCut(delivery.room, 1)
		default:
			return
		}
	}
}

func (d *Delivery) recordCut(room audience.Room, count int) {
	if count == 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cut.add(room, count)
}

func (d *Delivery) finalReports() []report {
	d.mu.Lock()
	defer d.mu.Unlock()
	for index := range d.held {
		d.cut.add(d.held[index].room, 1)
	}
	d.cut.merge(d.lost)
	reports := append(d.cut.reports(heldLossEvent), d.undelivered.reports(undeliveredEvent)...)
	if d.stranded > 0 {
		d.log.Warn("texts dropped with no gateway left, not reported", keyCount, d.stranded)
	}
	d.held, d.stranded = nil, 0
	d.lost, d.cut, d.undelivered = make(tally), make(tally), make(tally)
	return reports
}
