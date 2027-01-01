package scheduler

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

// Book keeps the schedules the desk writes. RemoveSchedule and SetSchedulePaused refuse an actor who may not write every project the schedule reaches, and report whether the schedule was there.
type Book interface {
	SnapshotSchedules() []schedule.Schedule
	AddSchedule(sched schedule.Schedule) error
	RemoveSchedule(name string, actor authz.Actor) (bool, error)
	SetSchedulePaused(name string, paused bool, actor authz.Actor) (bool, error)
	StampScheduleRun(name, stampedAt string) error
}

// Project is a project a schedule reaches.
type Project struct {
	Name string
	ID   string
}

// Projects answers for the projects the schedules reach.
type Projects interface {
	ProjectNamed(name string) (Project, error)
	SessionProjectName(session string) string
	RequireProjectWriter(project string, actor authz.Actor) error
}

// DeskNeeds is what the desk works with.
type DeskNeeds struct {
	Book         Book
	Projects     Projects
	ActorOf      func(principalID string) (authz.Actor, error)
	RequireAgent func(person, name string) error
	SessionLive  func(name string) bool
	Fire         func(ctx context.Context, name string) error
}

// Desk writes the schedules on behalf of the person who asks.
type Desk struct {
	needs DeskNeeds
}

// NewDesk returns the desk that works with needs.
func NewDesk(needs DeskNeeds) *Desk {
	return &Desk{needs: needs}
}

// All returns every schedule.
func (d *Desk) All() []schedule.Schedule {
	return d.needs.Book.SnapshotSchedules()
}

// SessionLive reports whether the session called name is there and not archived.
func (d *Desk) SessionLive(name string) bool {
	return d.needs.SessionLive(name)
}

// Add stores a new schedule created now by principal, who must be able to write the project it reaches.
func (d *Desk) Add(principal authz.Principal, sched schedule.Schedule, now time.Time) error {
	if err := d.checkNew(sched, now); err != nil {
		return err
	}
	project, err := d.projectOf(sched)
	if err != nil {
		return err
	}
	if writerErr := d.requireWriter(principal, project.Name); writerErr != nil {
		return writerErr
	}
	creator, err := d.needs.ActorOf(principal.ID)
	if err != nil {
		return err
	}
	if agentErr := d.requireAgent(creator, sched.Agent); agentErr != nil {
		return agentErr
	}
	sched.CreatedAt = stampOf(now)
	sched.CreatedBy = creator.Label()
	sched.ProjectID = project.ID
	return d.needs.Book.AddSchedule(sched)
}

// Remove drops the schedule called name.
func (d *Desk) Remove(principal authz.Principal, name string) error {
	actor, err := d.needs.ActorOf(principal.ID)
	if err != nil {
		return err
	}
	found, err := d.needs.Book.RemoveSchedule(name, actor)
	return foundOr(found, err, name)
}

// Pause stops the schedule called name from firing until it is resumed.
func (d *Desk) Pause(principal authz.Principal, name string) error {
	return d.setPaused(principal, name, true)
}

// Resume lets the schedule called name fire again and counts its cadence from now.
func (d *Desk) Resume(principal authz.Principal, name string, now time.Time) error {
	if err := d.requireNamedAgent(principal, name); err != nil {
		return err
	}
	if err := d.setPaused(principal, name, false); err != nil {
		return err
	}
	return d.needs.Book.StampScheduleRun(name, stampOf(now))
}

// Fire hands the task of the schedule called name to its session at once, whatever its cadence says.
func (d *Desk) Fire(ctx context.Context, principal authz.Principal, name string) error {
	if sched, found := named(d.All(), name); found {
		if err := d.requireWriter(principal, d.projectNameOf(sched)); err != nil {
			return err
		}
	}
	if err := d.requireNamedAgent(principal, name); err != nil {
		return err
	}
	return d.needs.Fire(ctx, name)
}

func (d *Desk) checkNew(sched schedule.Schedule, now time.Time) error {
	return schedule.Validate(sched, now)
}

func (d *Desk) requireNamedAgent(principal authz.Principal, name string) error {
	sched, found := named(d.All(), name)
	if !found {
		return nil
	}
	actor, err := d.needs.ActorOf(principal.ID)
	if err != nil {
		return err
	}
	return d.requireAgent(actor, sched.Agent)
}

func (d *Desk) requireAgent(actor authz.Actor, agentName string) error {
	if agentName == "" || actor.Principal == authz.LocalPrincipal {
		return nil
	}
	return d.needs.RequireAgent(actor.Person, agentName)
}

func (d *Desk) projectOf(sched schedule.Schedule) (Project, error) {
	name := d.projectNameOf(sched)
	if name == "" {
		return Project{}, nil
	}
	return d.needs.Projects.ProjectNamed(name)
}

func (d *Desk) projectNameOf(sched schedule.Schedule) string {
	if sched.Project != "" {
		return sched.Project
	}
	return d.needs.Projects.SessionProjectName(sched.Session)
}

func (d *Desk) requireWriter(principal authz.Principal, project string) error {
	if project == "" || principal.ID == authz.LocalPrincipal {
		return nil
	}
	actor, err := d.needs.ActorOf(principal.ID)
	if err != nil {
		return err
	}
	return d.needs.Projects.RequireProjectWriter(project, actor)
}

func (d *Desk) setPaused(principal authz.Principal, name string, paused bool) error {
	actor, err := d.needs.ActorOf(principal.ID)
	if err != nil {
		return err
	}
	found, err := d.needs.Book.SetSchedulePaused(name, paused, actor)
	return foundOr(found, err, name)
}

func foundOr(found bool, err error, name string) error {
	if err != nil {
		return err
	}
	if !found {
		return &schedule.NotFoundError{Name: name}
	}
	return nil
}

func named(schedules []schedule.Schedule, name string) (schedule.Schedule, bool) {
	for idx := range schedules {
		if schedules[idx].Name == name {
			return schedules[idx], true
		}
	}
	return schedule.Schedule{}, false
}

func stampOf(instant time.Time) string {
	return instant.UTC().Format(time.RFC3339)
}
