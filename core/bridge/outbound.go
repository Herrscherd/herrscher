package bridge

import (
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/outbox"
)

type outboundSettings struct {
	root     string
	session  string
	maxBytes int64
}

type turnOutbox struct {
	producer backend.FileProducer
	settings outboundSettings
	dir      string
	log      *slog.Logger
}

func beginTurnOutbox(log *slog.Logger, engine backend.Backend, settings outboundSettings) turnOutbox {
	producer, ok := fileProducerOf(engine)
	if !ok || settings.root == "" {
		return turnOutbox{}
	}
	if err := outbox.PurgeSession(settings.root, settings.session, time.Now()); err != nil {
		log.Warn("stale turn outboxes not purged", "err", err)
	}
	dir, err := outbox.NewTurnDir(settings.root, settings.session)
	if err != nil {
		log.Warn("turn outbox unavailable, this turn sends no files", "err", err)
		return turnOutbox{}
	}
	return turnOutbox{producer: producer, settings: settings, dir: dir, log: log}
}

func (t *turnOutbox) emitFiles(ctx context.Context, sink gateway.EventSink) {
	if t.dir == "" {
		return
	}
	files, refused := outbox.Vet(t.dir, t.producer.TakeFiles(), t.settings.maxBytes)
	names := make([]string, 0, len(refused))
	for _, refusal := range refused {
		t.log.Warn("outbound file refused, not sent", "file", refusal.Name, "err", refusal.Cause)
		names = append(names, refusal.Name)
	}
	if len(files) == 0 && len(names) == 0 {
		t.discard()
		return
	}
	if ctx.Err() != nil {
		t.log.Warn("turn ended before its outbound files were emitted, files dropped")
		t.discard()
		return
	}
	dir := t.dir
	t.dir = ""
	sink.Emit(contracts.Event{Body: contracts.TurnFilesEvent{Dir: dir, Files: files, Refused: names}})
}

func (t *turnOutbox) discard() {
	if t.dir == "" {
		return
	}
	if err := outbox.Remove(t.settings.root, t.dir); err != nil {
		t.log.Warn("turn outbox not removed", "err", err)
	}
	t.dir = ""
}
