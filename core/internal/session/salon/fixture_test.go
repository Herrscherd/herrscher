package salon

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
)

const (
	banyan  = "banyan"
	cypress = "cypress"
)

type readCall struct {
	channel string
	after   string
	at      time.Duration
}

type scriptedReader struct {
	contracts.ChannelReader

	begun    time.Time
	mu       sync.Mutex
	calls    []readCall
	failures int
	batches  [][]contracts.Message
}

func (r *scriptedReader) Read(_ context.Context, channel string, _ int, after string) ([]contracts.Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, readCall{channel: channel, after: after, at: time.Since(r.begun)})
	if r.failures > 0 {
		r.failures--
		return nil, context.DeadlineExceeded
	}
	if len(r.batches) == 0 {
		return nil, nil
	}
	batch := r.batches[0]
	r.batches = r.batches[1:]
	return batch, nil
}

func (r *scriptedReader) read() []readCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.calls)
}

func (r *scriptedReader) times() []time.Duration {
	var times []time.Duration
	for _, call := range r.read() {
		times = append(times, call.at)
	}
	return times
}

func newReader(batches ...[]contracts.Message) *scriptedReader {
	return &scriptedReader{begun: time.Now(), batches: batches}
}

type place struct{ kind, channel string }

type memoryCursors struct {
	mu      sync.Mutex
	saved   map[place]string
	settled map[place][]string
}

func (c *memoryCursors) Saved(kind, channel string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cursor, found := c.saved[place{kind, channel}]
	return cursor, found
}

func (c *memoryCursors) Settled(kind, channel string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.settled[place{kind, channel}]
}

func (c *memoryCursors) Keep(kind, channel, cursor string, settled []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saved[place{kind, channel}] = cursor
	c.settled[place{kind, channel}] = settled
}

type session struct {
	sources []audience.Source
	cursors *memoryCursors
	held    []string
	refuse  error
	onTake  func()

	mu     sync.Mutex
	taken  []contracts.Inbound
	reads  []*readledger.Entry
	behind []string
}

func newSession(sources ...audience.Source) *session {
	return &session{sources: sources, cursors: &memoryCursors{saved: make(map[place]string), settled: make(map[place][]string)}}
}

func (s *session) listener() *Listener {
	return New(Needs{
		Sources: func() []audience.Source { return s.sources },
		Cursors: s.cursors,
		Held:    func(string, string) []string { return s.held },
		Take:    s.take,
		Behind:  s.warnBehind,
		After:   time.After,
		Log:     slog.New(slog.DiscardHandler),
	})
}

func (s *session) take(_ context.Context, inbound contracts.Inbound, read *readledger.Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refuse != nil {
		return s.refuse
	}
	s.taken = append(s.taken, inbound)
	s.reads = append(s.reads, read)
	if s.onTake != nil {
		s.onTake()
	}
	return nil
}

func (s *session) warnBehind(channel string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.behind = append(s.behind, channel)
}

func (s *session) texts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var texts []string
	for index := range s.taken {
		texts = append(texts, s.taken[index].Text)
	}
	return texts
}

func listen(t *testing.T, s *session, lasting time.Duration, check func(t *testing.T, listener *Listener)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		for _, source := range s.sources {
			if reader, scripted := source.Reader.(*scriptedReader); scripted {
				reader.begun = time.Now()
			}
		}
		listener := s.listener()
		listener.Start(t.Context())
		time.Sleep(lasting)
		synctest.Wait()
		check(t, listener)
	})
}

func pinned(kind, channel string, reader contracts.ChannelReader) audience.Source {
	return audience.Source{Kind: kind, Feed: audience.Feed{Reader: reader, Channel: channel, Pinned: true}}
}

func human(id string) contracts.Message {
	return contracts.Message{ID: id, AuthorName: "Shan", AuthorID: "u1", Content: id}
}

func bots(count int) []contracts.Message {
	messages := make([]contracts.Message, count)
	for index := range messages {
		messages[index] = contracts.Message{ID: "bot", AuthorBot: true}
	}
	return messages
}
