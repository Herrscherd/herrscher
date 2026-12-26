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
	renewLease     func()
	onDayCapParked func()

	queueCapacity  int
	enqueueTimeout time.Duration
}

func newDriver(needs driverNeeds) *live.Session {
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
	driver := &live.Session{
		driverNeeds: needs,
		audience:    audience.New(needs.channel, needs.following),
		tongue:      voice.NewTongue(needs.messages, needs.language, needs.operator),
		signature:   voice.NewSignature(needs.incarnation, needs.agent),
	}
	driver.Bridge = bridgecall.New(bridgecall.Needs{Link: needs.link, GiveUp: func() { driver.Engine.Interrupt() }})
	driver.salons = driver.salonListener()
	driver.Delivery = delivery.New(delivery.Needs{
		Session:  needs.name,
		Audience: driver.Audience,
		Quiet:    needs.quiet,
		Stamp:    driver.Signature.Stamp,
		Language: driver.Tongue.Language,
		Spoken:   driver.Tongue.Spoken,
		After:    time.After,
		Log:      needs.log,
	})
	driver.Voice = voice.New(voice.Needs{
		Session:   needs.name,
		Audience:  driver.Audience,
		Delivery:  driver.Delivery,
		Quiet:     needs.quiet,
		Signature: driver.Signature,
		Tongue:    driver.Tongue,
		Files:     needs.files,
		Senders:   needs.fileSenders,
		Publish:   needs.publish,
		Log:       needs.log,
	})
	driver.Backlog = backlog.New(backlog.Needs{
		Session:  needs.name,
		Capacity: needs.queueCapacity,
		Patience: needs.enqueueTimeout,
		Store:    needs.kept,
		Refusal:  func() pause.Reason { return needs.gate.Check(needs.name).Reason },
		DayCap:   needs.onDayCapParked,
		Voice:    driver.Voice,
		Announce: func(event contracts.Event) { needs.publish(driver.Signature.Own(event)) },
		Text:     driver.Tongue.Text,
		Now:      time.Now,
		After:    time.After,
		Log:      needs.log,
	})
	driver.Compaction = driver.compactionRunner()
	driver.SignIns = needs.signInDesk.gateOf(driver)
	driver.Engine = driver.turnEngine()
	return driver
}
