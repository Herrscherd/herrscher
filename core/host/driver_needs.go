package host

import (
	"cmp"
	"io"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgecall"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/voice"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/otelexport"
)

const defaultEnqueueTimeout = 2 * time.Second

type driverNeeds struct {
	name        string
	incarnation string
	agent       string
	channel     string
	following   audience.Following
	link        *bridgelink.Link

	messages *clitext.Messages
	warnings io.Writer
	log      *slog.Logger
	language func() i18n.Language
	operator languageSource

	publish     func(contracts.Event)
	quiet       quiet.Gate
	files       *outfiles.Box
	fileSenders map[string]contracts.FileSender

	gate        budgetGate
	keepsAccess func() bool
	terms       func() modelcatalog.Terms
	signInDesk  *signInDesk
	policy      *compaction.Policy
	percent     func() int

	cursors   readCursors
	kept      parkedturns.Store
	sink      sessionSink
	persists  *inflight.Writes
	recalls   *memory.Recalls
	metrics   *metrics.Registry
	telemetry otelexport.Exporter

	sessions       *sessionTable
	renewLease     func(session string)
	onDayCapParked func()

	queueCapacity  int
	enqueueTimeout time.Duration
}

func newDriver(needs driverNeeds) *sessionDriver {
	needs.queueCapacity = cmp.Or(needs.queueCapacity, turnQueueCapacity)
	needs.enqueueTimeout = cmp.Or(needs.enqueueTimeout, defaultEnqueueTimeout)
	if needs.gate == nil {
		needs.gate = noBudgetGate{}
	}
	if needs.publish == nil {
		needs.publish = func(contracts.Event) {}
	}
	if needs.onDayCapParked == nil {
		needs.onDayCapParked = func() {}
	}
	driver := &sessionDriver{
		driverNeeds: needs,
		audience:    audience.New(needs.channel, needs.following),
		tongue:      voice.NewTongue(needs.messages, needs.language, needs.operator),
		signature:   voice.NewSignature(needs.incarnation, needs.agent),
		turn:        make(chan struct{}, 1),
	}
	driver.spending = sessionSpending{session: needs.name, model: driver.modelNow, keep: needs.sink.Usage, log: needs.log}
	driver.book = needs.openBook(driver.modelNow, driver.spending)
	driver.recorded = driver.book.Pick("")
	driver.bridge = bridgecall.New(bridgecall.Needs{Link: needs.link, GiveUp: driver.Interrupt})
	driver.salons = driver.salonListener()
	driver.delivery = delivery.New(delivery.Needs{
		Session:  needs.name,
		Audience: driver.audience,
		Quiet:    needs.quiet,
		Stamp:    driver.signature.Stamp,
		Language: driver.tongue.Language,
		Spoken:   driver.tongue.Spoken,
		After:    time.After,
		Log:      needs.log,
	})
	driver.voice = voice.New(voice.Needs{
		Session:   needs.name,
		Audience:  driver.audience,
		Delivery:  driver.delivery,
		Quiet:     needs.quiet,
		Signature: driver.signature,
		Tongue:    driver.tongue,
		Files:     needs.files,
		Senders:   needs.fileSenders,
		Publish:   needs.publish,
		Log:       needs.log,
	})
	driver.backlog = backlog.New(backlog.Needs{
		Session:  needs.name,
		Capacity: needs.queueCapacity,
		Patience: needs.enqueueTimeout,
		Store:    needs.kept,
		Refusal:  func() pause.Reason { return needs.gate.Check(needs.name).Reason },
		DayCap:   needs.onDayCapParked,
		Voice:    driver.voice,
		Announce: func(event contracts.Event) { needs.publish(driver.signature.Own(event)) },
		Text:     driver.tongue.Text,
		Now:      time.Now,
		After:    time.After,
		Log:      needs.log,
	})
	driver.compaction = driver.compactionRunner()
	driver.signIns = needs.signInDesk.gateOf(driver)
	return driver
}
