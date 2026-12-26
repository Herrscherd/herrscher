package fleet

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/runner"
)

// Store keeps the registered hosts and knows the sessions placed on them.
type Store interface {
	SnapshotHosts() []Host
	FindHost(name string) (Host, bool)
	HostGeneration(name string) uint64
	AddHost(host Host) error
	UpdateHost(name string, change func(*Host) error) (Host, error)
	UpdateHostAt(name string, generation uint64, change func(*Host) error) (Host, error)
	RemoveHost(name string) (bool, error)
	KnownHostsFile(name string) string
	SessionsOn(name string) int
	SessionsPlacedOn(name string) []string
}

// Connector reaches hosts.
type Connector interface {
	Open(host Host) (Runner, error)
	ScanKey(ctx context.Context, target string) (runner.HostKey, error)
}

// Source builds the binary a host runs.
type Source interface {
	Build(ctx context.Context, path, goos, goarch string) error
	Version(ctx context.Context) string
}

// Needs is what the desk works with. Source reports false when the daemon has no source checkout.
type Needs struct {
	Hosts   Store
	Connect Connector
	Source  func() (Source, bool)
	Now     func() time.Time
	Rounds  Rounds
	Launch  Launcher
}

// Desk registers hosts, checks them and brings the binary to them.
type Desk struct {
	hosts    Store
	connect  Connector
	source   func() (Source, bool)
	now      func() time.Time
	rounds   Rounds
	launch   Launcher
	startsMu sync.Mutex
	starting map[string]bool
}

// NewDesk returns the desk that works with needs.
func NewDesk(needs Needs) *Desk {
	launch := needs.Launch
	if launch == nil {
		launch = execLaunch
	}
	return &Desk{hosts: needs.Hosts, connect: needs.Connect, source: needs.Source, now: needs.Now, rounds: needs.Rounds, launch: launch, starting: make(map[string]bool)}
}

// Hosts returns the registered hosts, sorted by name.
func (d *Desk) Hosts() []Host {
	hosts := d.hosts.SnapshotHosts()
	slices.SortFunc(hosts, func(a, b Host) int { return strings.Compare(a.Name, b.Name) })
	return hosts
}

// Running counts the live sessions placed on the host called name.
func (d *Desk) Running(name string) int {
	return d.hosts.SessionsOn(name)
}

// Set applies change to the host called name.
func (d *Desk) Set(name string, change Change) error {
	if _, err := d.find(name); err != nil {
		return err
	}
	if change.Empty() {
		return ErrNothingToChange
	}
	_, err := d.hosts.UpdateHost(name, change.Apply)
	return d.orNotFound(name, err)
}

func (d *Desk) find(name string) (Host, error) {
	host, ok := d.hosts.FindHost(name)
	if !ok {
		return Host{}, NotRegistered(d.hosts.SnapshotHosts(), name)
	}
	return host, nil
}

func (d *Desk) orNotFound(name string, err error) error {
	if errors.Is(err, ErrUnknown) {
		return NotRegistered(d.hosts.SnapshotHosts(), name)
	}
	return err
}
