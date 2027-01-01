package host

import (
	"context"
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

func (t *sessionTable) equip(needs driverNeeds) driverNeeds {
	needs.messages = t.messages
	needs.log = obs.Stderr(false)
	needs.quiet = t.quiet
	needs.routing = t.noticeRoutes
	needs.placeOf = t.placeOf(needs.name)
	needs.files = outfiles.NewBox(outfiles.Needs{Root: t.outboxRoot, MaxBytes: t.outboundMaxBytes, Log: slog.Default()})
	needs.fileSenders = t.fileSenders
	needs.keepsAccess = connectionview.KeepsAccess(t.store, needs.name)
	needs.signInDesk = t.signIns()
	needs.policy, needs.percent = t.compactionOf(needs.name)
	needs.persists = t.persists
	needs.recalls = t.recalls
	needs.telemetry = t.telemetry
	needs.renewLease = func() { t.renewLease(needs.name) }
	needs.onDayCapParked = t.relief.Wake
	if t.store != nil {
		needs.cursors, needs.kept = t.store, t.store
	}
	return needs
}

func (t *sessionTable) placeOf(session string) func(string) noticeroute.Place {
	return func(surface string) noticeroute.Place {
		return noticeroute.Place{Surface: surface, Project: t.projectOf(session)}
	}
}

func (t *sessionTable) projectOf(session string) string {
	if t.store == nil {
		return ""
	}
	recorded, _ := t.store.FindSession(session)
	return recorded.Project
}

func runSession(ctx context.Context, sessions *sessionTable, acc *control.Acceptor, asked *consent.Broker, needs driverNeeds) {
	defer obs.CloseRead(acc)
	name := needs.name
	approvals := bridgelink.Approvals{Messages: sessions.messages, Language: needs.operator}
	if asked != nil {
		approvals.Ask = asked.Asker(name, consent.BridgeBound)
	}
	if approvals.Language == nil {
		approvals.Language = fixedLanguageSource(i18n.English)
	}
	bridge := bridgelink.NewServer(approvals)
	needs.link = bridge.Link()
	driver := newDriver(sessions.equip(needs))
	sessions.register(driver)
	driver.Backlog.Resume()
	driverCtx, stopDriver := context.WithCancel(ctx)
	driverDone := make(chan struct{})
	go func() {
		defer close(driverDone)
		driver.Run(driverCtx)
	}()
	defer sessions.retire(driver, stopDriver, driverDone)

	bridge.Serve(ctx, acc.Conns())
}
