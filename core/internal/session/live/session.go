// Package live holds the sessions that run: the parts each one is made of, and the table that finds them by name.
package live

import (
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgecall"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/session/salon"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/session/voice"
)

// Quiet is the quiet hours of the operator.
type Quiet interface {
	delivery.Quiet
	voice.Quiet
}

// Compaction is what a session needs to shorten its context.
type Compaction struct {
	Policy  *compaction.Policy
	Percent func() int
	Model   func() compaction.Model
	Record  func(ctx context.Context, runs []compaction.StageRun)
}

// Needs is what a live session relies on. Cursors, Kept, SignIns and Relay may be nil: the session then
// forgets where it stopped reading, keeps no turn, waits for no sign-in and answers every message itself.
// Relay hands a message read in a salon to the session its text names, and tells which one took it. Warn
// writes a line for whoever runs the host, and ErrorText says an error to a person.
type Needs struct {
	Name        string
	Incarnation string
	Agent       string
	Channel     string
	Following   audience.Following
	Link        *bridgelink.Link

	Messages  *clitext.Messages
	Language  func() i18n.Language
	Operator  func() i18n.Language
	ErrorText func(lang i18n.Language, err error) string

	Publish func(event contracts.Event)
	Quiet   Quiet
	Routing func() noticeroute.Policy
	PlaceOf func(surface string) noticeroute.Place
	Files   *outfiles.Box
	Senders map[string]gateway.FileSender

	Capacity  int
	Patience  time.Duration
	Kept      parkedturns.Store
	DayCap    func()
	Allowance func() turn.Allowance

	Cursors Cursors
	Relay   func(ctx context.Context, inbound gateway.Inbound) (child string, relayed bool, err error)

	Compaction Compaction
	SignIns    func(speaking *voice.Voice, tongue *voice.Tongue) *signinwait.Gate

	Book        *record.Book
	KeepsAccess func() bool
	Attachments func(ctx context.Context, message gateway.Message, hosts map[string]bool) []string
	Recalled    func(event contracts.Event, reply contracts.ReplyEvent) contracts.ReplyEvent
	Mentions    func(ctx context.Context, inbound gateway.Inbound) []contracts.TurnMention
	Project     func(project string)
	Begun       func()
	Identify    func() string
	Counters    turn.Counters

	Warn  func(lang i18n.Language, cause error, key clitext.Key, params clitext.Params)
	Now   func() time.Time
	After func(delay time.Duration) <-chan time.Time
	Log   *slog.Logger
}

// Session is one session that runs. Its parts are set by New and never replaced.
type Session struct {
	Name       string
	Audience   *audience.Audience
	Tongue     *voice.Tongue
	Signature  *voice.Signature
	Voice      *voice.Voice
	Delivery   *delivery.Delivery
	Bridge     *bridgecall.Calls
	Compaction *compaction.Runner
	Backlog    *backlog.Backlog
	SignIns    *signinwait.Gate
	Engine     *turn.Engine
	Salons     *salon.Listener

	needs Needs
}

// New puts the parts of a session together. Nothing runs until Run is called.
func New(needs Needs) *Session {
	session := &Session{
		Name:      needs.Name,
		Audience:  audience.New(needs.Channel, needs.Following),
		Tongue:    voice.NewTongue(needs.Messages, needs.Language, needs.Operator),
		Signature: voice.NewSignature(needs.Incarnation, needs.Agent),
		needs:     needs,
	}
	session.Bridge = bridgecall.New(bridgecall.Needs{Link: needs.Link, GiveUp: func() { session.Engine.Interrupt() }})
	session.Salons = session.listener()
	session.Delivery = delivery.New(delivery.Needs{
		Session:  needs.Name,
		Audience: session.Audience,
		Quiet:    needs.Quiet,
		Routing:  needs.Routing,
		PlaceOf:  needs.PlaceOf,
		Origin:   func() noticeroute.Origin { return session.Voice.Origin() },
		Stamp:    session.Signature.Stamp,
		Language: session.Tongue.Language,
		Spoken:   session.Tongue.Spoken,
		After:    needs.After,
		Log:      needs.Log,
	})
	session.Voice = voice.New(voice.Needs{
		Session:   needs.Name,
		Audience:  session.Audience,
		Delivery:  session.Delivery,
		Quiet:     needs.Quiet,
		Signature: session.Signature,
		Tongue:    session.Tongue,
		Files:     needs.Files,
		Senders:   needs.Senders,
		Publish:   needs.Publish,
		Log:       needs.Log,
	})
	session.Backlog = backlog.New(backlog.Needs{
		Session:  needs.Name,
		Capacity: needs.Capacity,
		Patience: needs.Patience,
		Store:    needs.Kept,
		Refusal:  func() pause.Reason { return needs.Allowance().Reason },
		DayCap:   needs.DayCap,
		Voice:    session.Voice,
		Announce: func(event contracts.Event) { needs.Publish(session.Signature.Own(event)) },
		Text:     session.Tongue.Text,
		Now:      needs.Now,
		After:    needs.After,
		Log:      needs.Log,
	})
	session.Compaction = session.compactor()
	session.SignIns = session.gate()
	session.Engine = session.engine()
	return session
}

func (s *Session) compactor() *compaction.Runner {
	return compaction.NewRunner(compaction.Needs{
		Session:     s.Name,
		Incarnation: s.needs.Incarnation,
		Policy:      s.needs.Compaction.Policy,
		Percent:     s.needs.Compaction.Percent,
		Model:       s.needs.Compaction.Model,
		Language:    s.Tongue.Chosen,
		Bridge:      s.Bridge,
		Voice:       s.Voice,
		Text:        s.Tongue.Text,
		Record:      s.needs.Compaction.Record,
		Warn: func(cause error, key clitext.Key, params map[string]any) {
			s.needs.Warn(s.Tongue.Language(), cause, key, params)
		},
		Now: s.needs.Now,
		Log: s.needs.Log.With("session", s.Name),
	})
}

func (s *Session) gate() *signinwait.Gate {
	if s.needs.SignIns == nil {
		return signinwait.Open()
	}
	return s.needs.SignIns(s.Voice, s.Tongue)
}

func (s *Session) engine() *turn.Engine {
	return turn.New(turn.Needs{
		Session:     s.Name,
		Link:        s.needs.Link,
		Backlog:     s.Backlog,
		Voice:       s.Voice,
		Signature:   s.Signature,
		Tongue:      s.Tongue,
		Delivery:    s.Delivery,
		Compaction:  s.Compaction,
		SignIns:     s.SignIns,
		Book:        s.needs.Book,
		Files:       s.needs.Files,
		Allowance:   s.needs.Allowance,
		KeepsAccess: s.needs.KeepsAccess,
		Attachments: func(ctx context.Context, message gateway.Message) []string {
			return s.needs.Attachments(ctx, message, s.Audience.AttachmentHosts())
		},
		Recalled: s.needs.Recalled,
		Mentions: s.needs.Mentions,
		Project:  s.needs.Project,
		Begun:    s.needs.Begun,
		Identify: s.needs.Identify,
		Counters: s.needs.Counters,
		Now:      s.needs.Now,
		Log:      s.needs.Log,
	})
}

// Run reads the salons and runs the turns until ctx ends, then lets the last deliveries through.
func (s *Session) Run(ctx context.Context) {
	running, cancel := context.WithCancel(ctx)
	defer s.Delivery.Stop(running)
	defer cancel()
	s.Salons.Start(running)
	s.Delivery.Start(running)
	s.Engine.Run(running)
}

// Bind changes who follows the session while it runs.
// RenameAgent makes the events this session publishes from now on name the agent called to, when it ran the agent called from.
func (s *Session) RenameAgent(from, to string) {
	s.Signature.RenameAgent(from, to)
}

func (s *Session) Bind(following audience.Following) {
	s.Audience.Bind(following)
	s.Salons.Reconcile()
	s.Delivery.Followed()
}

// Publish shows event to whoever watches the session from the host, and to none of its gateways.
func (s *Session) Publish(event contracts.Event) {
	s.needs.Publish(event)
}
