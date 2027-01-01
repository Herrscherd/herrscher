// Package following decides which gateways follow a session, and in which salon each one shows it.
package following

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

// Mode says what becomes of the gateways that already follow a session.
type Mode string

const (
	// Mirror keeps them.
	Mirror Mode = "mirror"
	// Transfer releases them.
	Transfer Mode = "transfer"
)

// ParseMode reads a mode, Mirror when raw is blank.
func ParseMode(raw string) (Mode, error) {
	switch mode := Mode(strings.TrimSpace(raw)); mode {
	case "":
		return Mirror, nil
	case Mirror, Transfer:
		return mode, nil
	default:
		return "", ErrMode
	}
}

// ParseLevel reads a notification level, audience.LevelAll when raw is blank.
func ParseLevel(raw string) (string, error) {
	switch level := strings.TrimSpace(raw); level {
	case "":
		return audience.LevelAll, nil
	case audience.LevelAll, audience.LevelAgreements:
		return level, nil
	default:
		return "", ErrLevel
	}
}

// Session is what the gateways of a recorded session are. Opened holds the salons opened for it, by gateway kind, without the adopted ones.
type Session struct {
	Title    string
	Person   string
	Gateways []string
	Levels   map[string]string
	Opened   map[string]string
}

// Binding makes a gateway follow a session. Salon is empty when the gateway keeps the one it has, and OpenedAt is zero unless the salon was opened for the session.
type Binding struct {
	Gateway  string
	Level    string
	Salon    string
	OpenedAt time.Time
	Transfer bool
	Adopted  bool
}

// Records keeps the gateways of the sessions. Bind fails with ErrSalonHeld when the salon is taken, and Release reports whether the gateway followed the session.
type Records interface {
	Followed(session string) (Session, error)
	Bind(session string, binding Binding) error
	Release(session, gateway string) (bool, error)
}

// Salons opens, archives and inspects the conversations of the running gateways.
type Salons interface {
	OpenSalon(ctx context.Context, gateway, under, title string, lang i18n.Language) (string, error)
	DiscardSalon(ctx context.Context, gateway, salon string) error
	CheckSalon(ctx context.Context, gateway, salon string) error
}

// Gateways knows the gateway kinds. Home returns the channel a running one shows things in by itself, and false when it does not run.
type Gateways interface {
	Installed(kind string) bool
	Home(kind string) (channel string, running bool)
}

// Needs is what a Desk works with. Rebind makes a running session talk to its recorded gateways, and reports whether it runs.
type Needs struct {
	Records  Records
	Salons   Salons
	Gateways Gateways
	Rebind   func(session string) bool
	Cut      func(kind string) bool
	Language func() i18n.Language
	Clock    func() time.Time
	Log      *slog.Logger
}

// Desk binds gateways to sessions and releases them, one change at a time for each session.
type Desk struct {
	needs Needs
	mu    sync.Mutex
	turns map[string]*sync.Mutex
}

// New returns a desk over needs.
func New(needs Needs) *Desk {
	return &Desk{needs: needs, turns: make(map[string]*sync.Mutex)}
}

// Request asks the gateway to follow a session, or to stop.
type Request struct {
	Session string
	Gateway string
	Mode    Mode
	Level   string
}

// Outcome is what follows the session after a change. Live tells it applies to the running session at once, and LeftOpen that a released salon could not be archived.
type Outcome struct {
	Gateways []string
	Levels   map[string]string
	Live     bool
	LeftOpen bool
}

// Follow makes a gateway follow a session, in a salon opened for it unless it already has one.
func (d *Desk) Follow(ctx context.Context, asked Request) (Outcome, error) {
	if err := d.check(asked.Session, asked.Gateway); err != nil {
		return Outcome{}, err
	}
	if d.switchedOff(asked.Gateway) {
		return Outcome{}, ErrGatewayCut
	}
	endTurn := d.takeTurn(asked.Session)
	defer endTurn()
	followed, err := d.needs.Records.Followed(asked.Session)
	if err != nil {
		return Outcome{}, err
	}
	binding := Binding{Gateway: asked.Gateway, Level: asked.Level, Transfer: asked.Mode == Transfer}
	if !slices.Contains(followed.Gateways, asked.Gateway) {
		binding.Salon, err = d.open(ctx, asked.Gateway, followed.Title)
		if err != nil {
			return Outcome{}, err
		}
		binding.OpenedAt = d.needs.Clock()
	}
	err = d.needs.Records.Bind(asked.Session, binding)
	switch {
	case errors.Is(err, ErrSalonHeld):
		return Outcome{}, ErrSalonInUse
	case err != nil:
		d.archive(ctx, asked.Gateway, binding.Salon)
		return Outcome{}, err
	}
	return d.settle(ctx, asked.Session, followed.dropped(asked))
}

// Unfollow releases a gateway from a session, and archives the salon that was opened for it.
func (d *Desk) Unfollow(ctx context.Context, session, gateway string) (Outcome, error) {
	if err := d.check(session, gateway); err != nil {
		return Outcome{}, err
	}
	endTurn := d.takeTurn(session)
	defer endTurn()
	followed, err := d.needs.Records.Followed(session)
	if err != nil {
		return Outcome{}, err
	}
	released, err := d.needs.Records.Release(session, gateway)
	if err != nil {
		return Outcome{}, err
	}
	if !released {
		return Outcome{}, ErrUnbound
	}
	return d.settle(ctx, session, map[string]string{gateway: followed.Opened[gateway]})
}

// Adoption asks a gateway to follow a session in a salon that already exists.
type Adoption struct {
	Session string
	Gateway string
	Level   string
	Salon   string
}

// Adopt makes a gateway follow a session in an existing salon, which is never archived.
func (d *Desk) Adopt(ctx context.Context, asked Adoption) (Outcome, error) {
	if err := d.check(asked.Session, asked.Gateway); err != nil {
		return Outcome{}, err
	}
	if d.switchedOff(asked.Gateway) {
		return Outcome{}, ErrGatewayCut
	}
	if asked.Salon == "" {
		return Outcome{}, ErrAdoptNothing
	}
	if _, running := d.needs.Gateways.Home(asked.Gateway); !running {
		return Outcome{}, ErrNoSalon
	}
	endTurn := d.takeTurn(asked.Session)
	defer endTurn()
	followed, err := d.needs.Records.Followed(asked.Session)
	if err != nil {
		return Outcome{}, err
	}
	if slices.Contains(followed.Gateways, asked.Gateway) {
		return Outcome{}, ErrAdoptBound
	}
	err = d.needs.Salons.CheckSalon(ctx, asked.Gateway, asked.Salon)
	if err != nil {
		return Outcome{}, err
	}
	err = d.needs.Records.Bind(asked.Session, Binding{Gateway: asked.Gateway, Level: asked.Level, Salon: asked.Salon, Adopted: true})
	if errors.Is(err, ErrSalonHeld) {
		return Outcome{}, ErrAdoptInUse
	}
	if err != nil {
		return Outcome{}, err
	}
	return d.settle(ctx, asked.Session, nil)
}

func (d *Desk) switchedOff(gateway string) bool {
	return d.needs.Cut != nil && d.needs.Cut(gateway)
}

func (d *Desk) check(session, gateway string) error {
	if !d.needs.Gateways.Installed(gateway) {
		return ErrGateway
	}
	followed, err := d.needs.Records.Followed(session)
	if err != nil {
		return err
	}
	if followed.Person == "" {
		return ErrUnlinked
	}
	return nil
}

func (d *Desk) takeTurn(session string) func() {
	d.mu.Lock()
	turn, known := d.turns[session]
	if !known {
		turn = &sync.Mutex{}
		d.turns[session] = turn
	}
	d.mu.Unlock()
	turn.Lock()
	return turn.Unlock
}

func (d *Desk) open(ctx context.Context, gateway, title string) (string, error) {
	home, running := d.needs.Gateways.Home(gateway)
	if !running {
		return "", ErrNoSalon
	}
	return d.needs.Salons.OpenSalon(ctx, gateway, home, title, d.needs.Language())
}

func (s Session) dropped(asked Request) map[string]string {
	if asked.Mode != Transfer {
		return nil
	}
	dropped := maps.Clone(s.Opened)
	delete(dropped, asked.Gateway)
	return dropped
}

func (d *Desk) settle(ctx context.Context, session string, released map[string]string) (Outcome, error) {
	live := d.needs.Rebind(session)
	leftOpen := false
	for _, gateway := range slices.Sorted(maps.Keys(released)) {
		if !d.archive(ctx, gateway, released[gateway]) {
			leftOpen = true
		}
	}
	followed, err := d.needs.Records.Followed(session)
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{Gateways: followed.Gateways, Levels: followed.levels(), Live: live, LeftOpen: leftOpen}, nil
}

func (d *Desk) archive(ctx context.Context, gateway, salon string) bool {
	if salon == "" {
		return true
	}
	if err := d.needs.Salons.DiscardSalon(ctx, gateway, salon); err != nil {
		d.needs.Log.Warn("the salon of a gateway was not archived", "gateway", gateway, "channel", salon, "err", err)
		return false
	}
	return true
}

func (s Session) levels() map[string]string {
	levels := make(map[string]string, len(s.Gateways))
	for _, gateway := range s.Gateways {
		levels[gateway] = audience.LevelAll
		if level := strings.TrimSpace(s.Levels[gateway]); level != "" {
			levels[gateway] = level
		}
	}
	return levels
}
