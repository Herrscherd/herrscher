package lifecycle

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

const maxSessions = 64

// Wanted is a session its caller asks for. An empty field leaves the choice to its agent, then to the instance. Gateways is the list as it was asked. CostGiven tells a cost cap the caller wrote, zero included, from one it left open.
type Wanted struct {
	Name       string
	Talks      home.Wish
	Launch     launch.Wish
	Options    Options
	CostGiven  bool
	Gateways   string
	Host       string
	Project    string
	Repository string
	Clone      string
	Branch     string
	Base       string
	Shared     bool
	Worktree   string
	Account    string
	Connection string
	Approvals  string
	Language   string
}

// Created is a session that runs. Shown is its channel as its gateway names it, and Homeless a session that has no project yet.
type Created struct {
	Session  Session
	Shown    string
	Homeless bool
	Notices  []contracts.Notice
	Gap      *ApprovalGap
}

type birth struct {
	session Session
	wanted  Wanted
	talks   home.Place
	owed    []contracts.Notice
}

// Create records a session, places it and starts it. Nothing of it remains when it is refused.
func (d *Desk) Create(ctx context.Context, wanted Wanted) (Created, error) {
	owner, err := d.Projects.Caller(ctx)
	if err != nil {
		return Created{}, err
	}
	planned, err := d.plan(ctx, wanted)
	if err != nil {
		return Created{}, err
	}
	planned.session.Owner = owner
	if err := d.Agents.Require(owner.Person, planned.session.Runtime.Agent); err != nil {
		return Created{}, err
	}
	room, err := d.Rooms.Take(ctx, planned.session.Host, wanted.Name, wanted.Project)
	if err != nil {
		return Created{}, err
	}
	defer room.Release()
	placed, err := d.Places.Place(ctx, planned.place())
	if err != nil {
		return Created{}, err
	}
	defer placed.Release()
	provisioned, err := d.provision(ctx, planned, placed)
	if err != nil {
		return Created{}, errors.Join(err, d.Places.Undo(ctx, placed))
	}
	planned.session.SoulFingerprint = provisioned.SoulFingerprint
	gap := d.gapOf(planned.session, provisioned.HookErr)
	if err := d.record(ctx, planned, placed, room); err != nil {
		return Created{}, err
	}
	d.startOrWarn(wanted.Name)
	created := Created{
		Session:  planned.session,
		Shown:    planned.talks.Shown(planned.session.Channel),
		Homeless: placed.Homeless,
		Notices:  bannerOf(planned, placed, provisioned.Servers),
		Gap:      gap,
	}
	d.announce(ctx, planned, created.Notices)
	return created, nil
}

// CheckPayment reports the project, host or account refusal that Create would meet, without creating anything.
func (d *Desk) CheckPayment(ctx context.Context, wanted Wanted) error {
	if err := d.Projects.CheckWriter(ctx, wanted.Project); err != nil {
		return err
	}
	runtime, err := d.Launches.Choose(ctx, wanted.Launch)
	if err != nil {
		return err
	}
	_, err = d.planPayment(ctx, wanted, runtime)
	return err
}

// Foresee returns the runtime that Create would settle on for wish, its provider named, without creating anything.
func (d *Desk) Foresee(ctx context.Context, wish launch.Wish) (launch.Runtime, error) {
	owner, err := d.Projects.Caller(ctx)
	if err != nil {
		return launch.Runtime{}, err
	}
	runtime, err := d.Launches.Choose(ctx, wish)
	if err != nil {
		return launch.Runtime{}, err
	}
	if err := d.Agents.Require(owner.Person, runtime.Agent); err != nil {
		return launch.Runtime{}, err
	}
	runtime = profiled(runtime, d.profileOf(runtime.Agent))
	runtime.Vendor, err = d.Launches.Vendor(ctx, runtime)
	if err != nil {
		return launch.Runtime{}, err
	}
	return runtime, nil
}

func profiled(runtime launch.Runtime, profile Profile) launch.Runtime {
	runtime.Vendor = cmp.Or(runtime.Vendor, profile.Backend)
	if !runtime.CmdGiven {
		runtime.Cmd = cmp.Or(profile.Cmd, runtime.Cmd)
	}
	return runtime
}

func (d *Desk) plan(ctx context.Context, wanted Wanted) (*birth, error) {
	if err := d.Projects.CheckWriter(ctx, wanted.Project); err != nil {
		return nil, err
	}
	if err := d.checkName(wanted.Name); err != nil {
		return nil, err
	}
	wanted.Talks.Current = d.Sessions.Home()
	talks, err := d.Homes.Choose(ctx, wanted.Talks)
	if err != nil {
		return nil, err
	}
	runtime, err := d.Launches.Choose(ctx, wanted.Launch)
	if err != nil {
		return nil, err
	}
	options, err := d.optionsOf(wanted, runtime.Agent, talks)
	if err != nil {
		return nil, err
	}
	payment, err := d.planPayment(ctx, wanted, runtime)
	if err != nil {
		return nil, err
	}
	approvals, err := d.checkChoices(wanted)
	if err != nil {
		return nil, err
	}
	settled := d.Launches.Settle(ctx, runtime, payment)
	err = d.Launches.CheckConnection(ctx, settled.Runtime, settled.Account, wanted.Connection)
	if err != nil {
		return nil, err
	}
	err = checkBranches(wanted)
	if err != nil {
		return nil, err
	}
	announced, err := d.Homes.AnnouncedBy(talks, options.Gateways)
	if err != nil {
		return nil, err
	}
	return &birth{
		wanted: wanted,
		talks:  announced,
		owed:   settled.Notices,
		session: Session{
			Name:       wanted.Name,
			Runtime:    settled.Runtime,
			Host:       payment.Host,
			Account:    settled.Account,
			Connection: wanted.Connection,
			Language:   wanted.Language,
			Approvals:  approvals,
			Options:    options,
		},
	}, nil
}

func checkBranches(wanted Wanted) error {
	if wanted.Branch != "" && wanted.Shared {
		return refused(ErrBranchShared, clitext.SessionCreateBranchShared, clitext.Params{clitext.ParamBranch: strconv.Quote(wanted.Branch)})
	}
	if wanted.Worktree != "" && (wanted.Branch != "" || wanted.Base != "" || wanted.Shared || wanted.Clone != "") {
		return refused(ErrWorktreeConflict, clitext.SessionCreateWorktreeConflict, nil)
	}
	return nil
}

func (d *Desk) checkName(name string) error {
	if _, taken := d.Sessions.Find(name); taken {
		return &ExistsError{Name: name}
	}
	if d.Sessions.Count() >= maxSessions {
		return &LimitError{Max: maxSessions}
	}
	return nil
}

func (d *Desk) optionsOf(wanted Wanted, agent string, talks home.Place) (Options, error) {
	options := wanted.Options
	if options.MemoryProject != "" && !d.Projects.Named(options.MemoryProject) {
		return Options{}, &MemoryProjectError{Name: options.MemoryProject}
	}
	gateways, err := d.gatewaysOf(wanted.Gateways, talks.ServedByChat())
	if err != nil {
		return Options{}, err
	}
	options.Gateways = gateways
	if !wanted.CostGiven {
		options.Caps.Cost = cmp.Or(d.profileOf(agent).SessionCost, d.Sessions.Defaults().SessionCost)
	}
	return options, nil
}

func (d *Desk) profileOf(agent string) Profile {
	if agent == "" {
		return Profile{}
	}
	profile, known := d.Agents.Profile(agent)
	if !known {
		return Profile{}
	}
	return profile
}

func (d *Desk) planPayment(ctx context.Context, wanted Wanted, runtime launch.Runtime) (launch.Payment, error) {
	requested := wanted.Host
	if requested == "" {
		requested = d.profileOf(runtime.Agent).Host
	}
	host, err := d.Projects.HostFor(wanted.Project, requested)
	if err != nil {
		return launch.Payment{}, err
	}
	planned, err := d.Launches.PlanAccount(ctx, runtime, host, wanted.Account)
	if err != nil {
		return launch.Payment{}, err
	}
	return launch.Payment{Host: host, Asked: wanted.Account, Planned: planned}, nil
}

func (d *Desk) checkChoices(wanted Wanted) (string, error) {
	parent := wanted.Options.Parent
	if parent != "" && slices.Contains(d.Sessions.Ancestry(parent), wanted.Name) {
		return "", &AncestryError{Session: wanted.Name, Parent: parent}
	}
	approvals := cmp.Or(wanted.Approvals, d.Sessions.Defaults().Approvals)
	if approvals != "" {
		if err := d.Approvals.CheckMode(approvals); err != nil {
			return "", err
		}
	}
	return approvals, checkRefs(wanted.Base, wanted.Branch)
}

func checkRefs(base, branch string) error {
	if err := gitref.CheckBase(base); err != nil {
		return refused(err, clitext.WorktreeFlagBase, clitext.Params{clitext.ParamRef: strconv.Quote(base)})
	}
	if branch == "" {
		return nil
	}
	if err := gitref.CheckBranch(branch); err != nil {
		return refused(err, clitext.WorktreeBranchInvalid, clitext.Params{clitext.ParamBranch: strconv.Quote(branch)})
	}
	return nil
}

func (b *birth) place() workplace.Wanted {
	return workplace.Wanted{
		Session:    b.session.Name,
		Host:       b.session.Host,
		Project:    b.wanted.Project,
		Repository: b.wanted.Repository,
		Clone:      b.wanted.Clone,
		Branch:     b.wanted.Branch,
		Base:       b.wanted.Base,
		Agent:      b.session.Runtime.Agent,
		Shared:     b.wanted.Shared,
		Worktree:   b.wanted.Worktree,
	}
}

func (d *Desk) provision(ctx context.Context, planned *birth, placed workplace.Placed) (Provisioned, error) {
	session := &planned.session
	session.Project, session.Repository = placed.Project, placed.Repository
	session.Folder, session.Directory = placed.Folder, placed.RunsIn()
	session.Base, session.Scratch = placed.Base, placed.Scratch
	return d.Folders.Provision(ctx, Provisioning{
		Session:       session.Name,
		Agent:         session.Runtime.Agent,
		Parent:        session.Options.Parent,
		Host:          session.Host,
		Folder:        session.Folder,
		Language:      session.Language,
		AsksApprovals: session.Approvals != "",
		Launch: func(ctx context.Context, profile Profile) (Launched, error) {
			return d.settleLaunch(ctx, session, profile)
		},
	})
}

func (d *Desk) settleLaunch(ctx context.Context, session *Session, profile Profile) (Launched, error) {
	runtime := &session.Runtime
	*runtime = profiled(*runtime, profile)
	kind, err := d.Launches.Vendor(ctx, *runtime)
	if err != nil {
		return Launched{}, err
	}
	if session.Approvals != "" {
		runtime.Vendor = cmp.Or(runtime.Vendor, kind)
	}
	return Launched{Kind: kind, Gated: session.Approvals != "" && d.Approvals.Gated(runtime.Vendor)}, nil
}

func (d *Desk) record(ctx context.Context, planned *birth, placed workplace.Placed, room Room) error {
	session := &planned.session
	opened, err := d.Homes.Open(ctx, planned.talks, d.Sessions.Title(session.Name), d.languageOf(session.Language))
	if err != nil {
		return errors.Join(err, d.Places.Undo(ctx, placed))
	}
	session.Channel, session.OwnsChannel, session.ChannelType = opened.Channel, opened.Owned, opened.Type
	session.OpenedAt = d.openedAt(*session)
	unsaved := room.Add(*session)
	if unsaved == nil {
		return nil
	}
	undone := d.Places.Undo(ctx, placed)
	for _, left := range d.Homes.Tidy(ctx, session.conversation()) {
		d.Log.WarnContext(ctx, "channel of a session that was not created is left open", "session", session.Name, "err", left)
	}
	return errors.Join(notSaved(unsaved), undone)
}

func (d *Desk) openedAt(session Session) map[string]string {
	if !session.OwnsChannel || len(session.Options.Gateways) == 0 {
		return nil
	}
	instant := d.Now().UTC().Format(time.RFC3339)
	instants := make(map[string]string, len(session.Options.Gateways))
	for _, gateway := range session.Options.Gateways {
		instants[gateway] = instant
	}
	return instants
}

func (d *Desk) announce(ctx context.Context, planned *birth, banner []contracts.Notice) {
	session := planned.session
	if planned.talks.Announced() {
		d.notify(ctx, "", planned, banner)
	} else {
		d.Log.WarnContext(ctx, "session banner not sent, no running gateway owns its conversation", "session", session.Name, "gateways", session.Options.Gateways)
	}
	d.notify(ctx, session.Name, planned, planned.owed)
}

func (d *Desk) notify(ctx context.Context, about string, planned *birth, notices []contracts.Notice) {
	var gateways []string
	if planned.talks.Adopted != "" {
		gateways = planned.session.Options.Gateways
	}
	lang := d.languageOf(planned.session.Language)
	for _, notice := range notices {
		d.Notices.Notify(ctx, about, planned.talks.Home, gateways, planned.session.Channel, lang, notice)
	}
}
