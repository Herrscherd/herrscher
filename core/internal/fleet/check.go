package fleet

import (
	"context"
	"errors"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
)

const (
	roundLimit = 20 * time.Second
	reachLimit = 2 * roundLimit

	startWaitLimit    = 2 * time.Minute
	startPollInterval = 5 * time.Second

	// CheckLimit bounds the three rounds of a check, one after the other.
	CheckLimit = roundLimit + reachLimit + roundLimit
)

// Rounds bounds each stage of a check, so that a slow one leaves the next its time.
type Rounds struct {
	Version time.Duration
	Reach   time.Duration
	Probe   time.Duration
	Launch  time.Duration
	Wait    time.Duration
	Poll    time.Duration
}

// DefaultRounds returns the bounds whose sum is CheckLimit.
func DefaultRounds() Rounds {
	return Rounds{Version: roundLimit, Reach: reachLimit, Probe: roundLimit, Launch: startLaunchLimit, Wait: startWaitLimit, Poll: startPollInterval}
}

// Item is one thing a check looks at on a host.
type Item string

// The things a check looks at on a host that answers.
const (
	ItemHerrscher Item = "herrscher"
	ItemWorkspace Item = "workspace"
	ItemGit       Item = "git"
)

// Finding is one remark of a check: a sentence of the catalogue, its cause, or the cause alone when Key is empty.
type Finding struct {
	Key    clitext.Key
	Params clitext.Params
	Cause  error
}

// Report is what a check saw on Host, whose record holds the measures. A nil flag was not observed.
type Report struct {
	Host      Host
	Reachable bool
	Herrscher string
	Drift     bool
	Workspace *bool
	Git       *bool
	// Unknown lists what the host did not answer about in time.
	Unknown  []Item
	Sessions int
	// Load is the load this check read, nil when it read none.
	Load     *float64
	Findings []Finding
}

// Check looks at the host called name, records what it measured and reports it.
func (d *Desk) Check(ctx context.Context, name string) (Report, error) {
	generation := d.hosts.HostGeneration(name)
	host, err := d.find(name)
	if err != nil {
		return Report{}, err
	}
	run, err := d.connect.Open(host)
	if err != nil {
		return Report{}, err
	}
	var wanted string
	within(ctx, d.rounds.Version, func(ctx context.Context) { wanted = d.sourceVersion(ctx) })
	measuredAt := d.now()
	report := Report{Host: host}
	within(ctx, d.rounds.Reach, func(ctx context.Context) { report.reach(ctx, run, wanted) })
	var measured measures
	within(ctx, d.rounds.Probe, func(ctx context.Context) { measured = d.measure(ctx, host, run, report.Reachable) })
	report.Findings = append(report.Findings, measured.findings(host)...)
	report.Host, err = d.hosts.UpdateHostAt(name, generation, func(current *Host) error {
		measured.record(current, host.HostKey, report.Reachable, measuredAt)
		return nil
	})
	if err != nil {
		return Report{}, d.orNotFound(name, err)
	}
	report.Sessions, report.Load = d.hosts.SessionsOn(name), measured.load
	return report, nil
}

func within(ctx context.Context, limit time.Duration, round func(context.Context)) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	round(ctx)
}

func (d *Desk) sourceVersion(ctx context.Context) string {
	source, ok := d.source()
	if !ok {
		return ""
	}
	return source.Version(ctx)
}

func (r *Report) reach(ctx context.Context, run Runner, wanted string) {
	if err := answer(ctx, run); err != nil {
		r.unreached(err)
		return
	}
	r.Reachable = true
	var binary binaryCheck
	var workspace, git observation
	together(
		func() { binary = checkBinary(ctx, run, r.Host, wanted) },
		func() { workspace = checkWorkspace(ctx, run, r.Host.Workspace) },
		func() { git = checkGit(ctx, run) },
	)
	r.Herrscher, r.Drift = binary.version, binary.drift
	r.Workspace, r.Git = workspace.flag(), git.flag()
	r.note(ItemHerrscher, binary.observation)
	r.note(ItemWorkspace, workspace)
	r.note(ItemGit, git)
}

func (r *Report) unreached(err error) {
	r.Findings = append(r.Findings, Finding{Key: clitext.HostFaultUnreachable, Cause: shortened(err)})
	if errors.Is(err, ErrTimedOut) {
		r.Unknown = []Item{ItemHerrscher, ItemWorkspace, ItemGit}
		return
	}
	r.Workspace, r.Git = new(false), new(false)
}

func (r *Report) note(item Item, seen observation) {
	if seen.unknown {
		r.Unknown = append(r.Unknown, item)
	}
	r.Findings = append(r.Findings, seen.findings...)
}

type observation struct {
	ok       bool
	unknown  bool
	findings []Finding
}

func (o observation) flag() *bool {
	if o.unknown {
		return nil
	}
	return &o.ok
}

func remarked(finding Finding) observation {
	return observation{findings: []Finding{finding}}
}

func unanswered(key clitext.Key, err error) observation {
	return observation{unknown: errors.Is(err, ErrTimedOut), findings: []Finding{{Key: key, Cause: shortened(err)}}}
}

func shortened(err error) error {
	if errors.Is(err, ErrTimedOut) {
		return ErrTimedOut
	}
	return err
}

type binaryCheck struct {
	observation

	version string
	drift   bool
}

func checkBinary(ctx context.Context, run Runner, host Host, wanted string) binaryCheck {
	if host.Bin == "" {
		return binaryCheck{observation: remarked(Finding{Key: clitext.HostCheckNoProvision, Params: clitext.Params{clitext.ParamHost: host.Name}})}
	}
	if _, err := capture(ctx, run, host.Bin, "--help"); err != nil {
		return binaryCheck{observation: unanswered(clitext.HostCheckUnanswered, err)}
	}
	if wanted == "" || host.Version == wanted {
		return binaryCheck{version: host.Version}
	}
	drift := Finding{Key: clitext.HostCheckDrift, Params: clitext.Params{
		clitext.ParamVersion: host.Version,
		clitext.ParamSource:  wanted,
		clitext.ParamHost:    host.Name,
	}}
	return binaryCheck{observation: remarked(drift), version: host.Version, drift: true}
}

func checkWorkspace(ctx context.Context, run Runner, workspace string) observation {
	if workspace == "" {
		return remarked(Finding{Key: clitext.HostCheckNoWorkspace})
	}
	_, err := capture(ctx, run, "test", "-d", workspace)
	switch {
	case err == nil:
		return observation{ok: true}
	case errors.Is(err, ErrTimedOut):
		return unanswered(clitext.HostCheckWorkspaceTimeout, err)
	}
	return remarked(Finding{Key: clitext.HostCheckWorkspaceMissing, Params: clitext.Params{clitext.ParamPath: workspace}})
}

func checkGit(ctx context.Context, run Runner) observation {
	_, err := capture(ctx, run, "git", "--version")
	switch {
	case err == nil:
		return observation{ok: true}
	case errors.Is(err, ErrTimedOut):
		return unanswered(clitext.HostCheckGitTimeout, err)
	}
	return remarked(Finding{Key: clitext.HostCheckGitMissing})
}

type measures struct {
	key          runner.HostKey
	keyErr       error
	digest       string
	load         *float64
	resources    *runner.Resources
	resourcesErr error
}

func (d *Desk) measure(ctx context.Context, host Host, run Runner, reachable bool) measures {
	var seen measures
	scanKey := func() {
		if host.SSH != "" {
			seen.key, seen.keyErr = d.connect.ScanKey(ctx, host.SSH)
		}
	}
	if !reachable {
		scanKey()
		return seen
	}
	together(
		scanKey,
		func() { seen.digest = readDigest(ctx, run, host.Bin) },
		func() { seen.load = readLoad(ctx, run) },
		func() { seen.resources, seen.resourcesErr = readResources(ctx, run) },
	)
	return seen
}

func readDigest(ctx context.Context, run Runner, bin string) string {
	if bin == "" {
		return ""
	}
	answered, err := capture(ctx, run, runner.BinaryDigestArgv(bin)...)
	if err != nil {
		return ""
	}
	digest, err := runner.ParseDigest(answered)
	if err != nil {
		return ""
	}
	return digest
}

func readLoad(ctx context.Context, run Runner) *float64 {
	answered, err := capture(ctx, run, runner.LoadArgv()...)
	if err != nil {
		return nil
	}
	load, err := runner.ParseLoad(answered)
	if err != nil {
		return nil
	}
	return &load
}

func readResources(ctx context.Context, run Runner) (*runner.Resources, error) {
	answered, err := capture(ctx, run, runner.ResourcesArgv()...)
	if err != nil {
		return nil, err
	}
	resources, err := runner.ParseResources(answered)
	if err != nil {
		return nil, err
	}
	return &resources, nil
}

func (m *measures) findings(host Host) []Finding {
	var found []Finding
	switch {
	case host.SSH == "":
	case errors.Is(m.keyErr, context.DeadlineExceeded):
		found = append(found, Finding{Key: clitext.HostFaultKeyUnreadable, Cause: ErrTimedOut})
	case m.keyErr != nil:
		found = append(found, Finding{Cause: m.keyErr})
	case m.key.Fingerprint != host.HostKey:
		found = append(found, Finding{Key: clitext.HostKeyChangedNotice, Params: clitext.Params{
			clitext.ParamHost:        host.Name,
			clitext.ParamPinned:      host.HostKey,
			clitext.ParamFingerprint: m.key.Fingerprint,
		}})
	}
	if m.digest != "" && m.digest != host.BinSHA256 {
		found = append(found, Finding{Key: clitext.HostFaultBinaryChanged})
	}
	if m.resourcesErr != nil {
		found = append(found, Finding{Key: clitext.HostResourcesUnreadable, Params: clitext.Params{clitext.ParamHost: host.Name}})
	}
	return found
}

func (m *measures) record(host *Host, pinned string, reachable bool, measuredAt time.Time) {
	scanned := m.key.Fingerprint
	if scanned != "" && host.HostKey == pinned && scanned != host.HostKey {
		host.KeyChanged = scanned
	}
	if m.load != nil {
		host.Load, host.LoadAt = m.load, &measuredAt
	}
	host.Reachable, host.ReachableAt = &reachable, &measuredAt
	if m.resources != nil {
		host.Cores, host.MemoryBytes, host.ResourcesAt = m.resources.CPUs, m.resources.MemoryBytes, &measuredAt
		host.MemoryUsedBytes = memoryUsed(*m.resources)
	}
}

func memoryUsed(resources runner.Resources) *uint64 {
	if resources.AvailableBytes == nil || *resources.AvailableBytes > resources.MemoryBytes {
		return nil
	}
	return new(resources.MemoryBytes - *resources.AvailableBytes)
}
