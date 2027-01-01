package scheduler

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

var errHidden = errors.New("the agent is hidden from the person")

type deskBook struct {
	rows    []schedule.Schedule
	added   []schedule.Schedule
	paused  []string
	stamped []string
}

func (b *deskBook) SnapshotSchedules() []schedule.Schedule {
	return append([]schedule.Schedule(nil), b.rows...)
}

func (b *deskBook) AddSchedule(sched schedule.Schedule) error {
	b.added = append(b.added, sched)
	return nil
}

func (b *deskBook) RemoveSchedule(string, authz.Actor) (bool, error) { return true, nil }

func (b *deskBook) SetSchedulePaused(name string, _ bool, _ authz.Actor) (bool, error) {
	b.paused = append(b.paused, name)
	return true, nil
}

func (b *deskBook) StampScheduleRun(name, _ string) error {
	b.stamped = append(b.stamped, name)
	return nil
}

type deskProjects struct{}

func (deskProjects) ProjectNamed(name string) (Project, error) { return Project{Name: name}, nil }

func (deskProjects) SessionProjectName(string) string { return "" }

func (deskProjects) RequireProjectWriter(string, authz.Actor) error { return nil }

type agentRefusal struct {
	refusedPerson string
	asked         []string
}

func (r *agentRefusal) require(person, name string) error {
	r.asked = append(r.asked, person+"/"+name)
	if person == r.refusedPerson {
		return errHidden
	}
	return nil
}

func deskWith(book *deskBook, refusal *agentRefusal) *Desk {
	return NewDesk(DeskNeeds{
		Book:     book,
		Projects: deskProjects{},
		ActorOf: func(principalID string) (authz.Actor, error) {
			if principalID == authz.LocalPrincipal {
				return authz.Actor{Principal: authz.LocalPrincipal, Person: authz.LocalPersonID}, nil
			}
			return authz.PersonActor(principalID), nil
		},
		RequireAgent: refusal.require,
		SessionLive:  func(string) bool { return true },
		Fire:         func(context.Context, string) error { return nil },
	})
}

func scoutDigest() schedule.Schedule {
	return schedule.Schedule{Name: "digest", Every: "30m", Task: "t", Agent: "scout"}
}

func TestAddRefusesAnAgentHiddenFromTheCreator(t *testing.T) {
	book := &deskBook{}
	refusal := &agentRefusal{refusedPerson: "sam"}
	err := deskWith(book, refusal).Add(authz.Principal{ID: "sam"}, scoutDigest(), mkHostTime(t, "2026-08-25 09:00"))
	if !errors.Is(err, errHidden) {
		t.Fatalf("Add gave %v, want the visibility refusal", err)
	}
	if len(book.added) != 0 {
		t.Fatalf("Add stored %d schedules, want none", len(book.added))
	}
}

func TestAddAcceptsAnAgentTheCreatorMayUse(t *testing.T) {
	book := &deskBook{}
	refusal := &agentRefusal{refusedPerson: "someone-else"}
	err := deskWith(book, refusal).Add(authz.Principal{ID: "sam"}, scoutDigest(), mkHostTime(t, "2026-08-25 09:00"))
	if err != nil {
		t.Fatalf("Add gave %v, want nil", err)
	}
	if len(book.added) != 1 || refusal.asked[0] != "sam/scout" {
		t.Fatalf("stored %d schedules, asked %v, want one stored after asking sam/scout", len(book.added), refusal.asked)
	}
}

func TestResumeRefusesAScheduleWhoseAgentIsHiddenFromThePerson(t *testing.T) {
	book := &deskBook{rows: []schedule.Schedule{scoutDigest()}}
	refusal := &agentRefusal{refusedPerson: "sam"}
	err := deskWith(book, refusal).Resume(authz.Principal{ID: "sam"}, "digest", mkHostTime(t, "2026-08-25 09:00"))
	if !errors.Is(err, errHidden) {
		t.Fatalf("Resume gave %v, want the visibility refusal", err)
	}
	if len(book.paused) != 0 || len(book.stamped) != 0 {
		t.Fatalf("Resume wrote paused=%v stamped=%v, want nothing", book.paused, book.stamped)
	}
}

func TestFireRefusesAScheduleWhoseAgentIsHiddenFromThePerson(t *testing.T) {
	book := &deskBook{rows: []schedule.Schedule{scoutDigest()}}
	fired := false
	refusal := &agentRefusal{refusedPerson: "sam"}
	desk := NewDesk(DeskNeeds{
		Book:         book,
		Projects:     deskProjects{},
		ActorOf:      func(id string) (authz.Actor, error) { return authz.PersonActor(id), nil },
		RequireAgent: refusal.require,
		SessionLive:  func(string) bool { return true },
		Fire: func(context.Context, string) error {
			fired = true
			return nil
		},
	})
	if err := desk.Fire(t.Context(), authz.Principal{ID: "sam"}, "digest"); !errors.Is(err, errHidden) {
		t.Fatalf("Fire gave %v, want the visibility refusal", err)
	}
	if fired {
		t.Fatal("Fire handed a hidden agent's task to its session")
	}
}

func TestTheLocalOperatorIsNotAskedAboutAgentVisibility(t *testing.T) {
	book := &deskBook{rows: []schedule.Schedule{scoutDigest()}}
	refusal := &agentRefusal{refusedPerson: authz.LocalPersonID}
	desk := deskWith(book, refusal)
	if err := desk.Add(authz.Principal{ID: authz.LocalPrincipal}, scoutDigest(), mkHostTime(t, "2026-08-25 09:00")); err != nil {
		t.Fatalf("Add for the operator gave %v, want nil", err)
	}
	if err := desk.Resume(authz.Principal{ID: authz.LocalPrincipal}, "digest", mkHostTime(t, "2026-08-25 09:00")); err != nil {
		t.Fatalf("Resume for the operator gave %v, want nil", err)
	}
	if len(refusal.asked) != 0 {
		t.Fatalf("the operator was checked against %v, want no check", refusal.asked)
	}
}

func TestAScheduleWithoutAgentNeedsNoAgentCheck(t *testing.T) {
	book := &deskBook{rows: []schedule.Schedule{{Name: "digest", Session: "live", Every: "30m", Task: "t"}}}
	refusal := &agentRefusal{refusedPerson: "sam"}
	if err := deskWith(book, refusal).Resume(authz.Principal{ID: "sam"}, "digest", mkHostTime(t, "2026-08-25 09:00")); err != nil {
		t.Fatalf("Resume gave %v, want nil", err)
	}
	if len(refusal.asked) != 0 {
		t.Fatalf("asked %v for a schedule without agent, want none", refusal.asked)
	}
}
