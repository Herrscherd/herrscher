package skilllibrary

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/skills"
)

// ErrNoProposalFile reports a file that a proposal does not hold.
var ErrNoProposalFile = errors.New("the proposal holds no such file")

// Submission is content a person or an agent proposes for a skill.
type Submission struct {
	Skill   string
	Origin  Origin
	Sender  Sender
	Content fs.FS
	Note    string
}

// Submitted is a proposal as it was recorded, with what the check of its content noticed.
type Submitted struct {
	Proposal Proposal
	Findings []skills.Finding
}

// Pending is an open proposal and the skill it is for.
type Pending struct {
	Skill    string
	Proposal Proposal
}

// ReviewFault is a skill, or one of its proposals when ID is set, that the review could not read.
type ReviewFault struct {
	Skill string
	ID    int
	Err   error
}

// Review is what waits for a decision. Faults is for the local operator only.
type Review struct {
	Pending []Pending
	Faults  []ReviewFault
}

// ProposalDetail is a proposal compared with the current version of its skill.
type ProposalDetail struct {
	Skill    Skill
	Proposal Proposal
	Files    []FileDiff
	Checks   []string
}

// ProposalFile is one file of a proposal. A binary file has no Text.
type ProposalFile struct {
	Binary bool
	Bytes  int
	Text   string
}

// Propose records a submission beside a skill the actor can read.
func (d *Desk) Propose(ctx context.Context, actor authz.Actor, sub Submission) (Submitted, error) {
	author, err := NewAuthor(actor.Person)
	if err != nil {
		return Submitted{}, err
	}
	prop, findings, err := d.needs.Library.Propose(ctx, sub.Skill, author, sub.Origin, sub.Sender, sub.Content, sub.Note, d.rightsOf(actor).read)
	if err != nil {
		return Submitted{}, veiled(actor, err)
	}
	return Submitted{Proposal: prop, Findings: findings}, nil
}

// Review returns the open proposals of every skill the actor can read.
func (d *Desk) Review(actor authz.Actor) (Review, error) {
	listed, err := d.needs.Library.scan()
	if err != nil {
		return Review{}, err
	}
	if listErr := listed.recordErr(); listErr != nil {
		slog.Warn("skill proposals: the library listing is incomplete", "err", listErr)
	}
	var review Review
	for _, failure := range listed.failures {
		review.Faults = append(review.Faults, ReviewFault{Skill: failure.name, Err: failure.err})
	}
	allowed := d.rightsOf(actor)
	for _, skill := range listed.skills {
		visible := allowed.reads(skill.Owner())
		if !visible && !actor.IsLocal() {
			continue
		}
		found := d.reviewOf(skill.Name())
		if visible {
			review.Pending = append(review.Pending, found.Pending...)
		}
		review.Faults = append(review.Faults, found.Faults...)
	}
	return review.shownTo(actor), nil
}

// ReviewOf returns the open proposals of the skill name.
func (d *Desk) ReviewOf(actor authz.Actor, name string) (Review, error) {
	skill, err := d.Skill(actor, name)
	if err != nil {
		return Review{}, err
	}
	return d.reviewOf(skill.Name()).shownTo(actor), nil
}

func (d *Desk) reviewOf(name string) Review {
	found, err := d.needs.Library.Proposals(name)
	review := Review{Faults: reviewFaults(name, err)}
	for index := range found {
		if found[index].Status == StatusOpen {
			review.Pending = append(review.Pending, Pending{Skill: name, Proposal: found[index]})
		}
	}
	return review
}

func (r Review) shownTo(actor authz.Actor) Review {
	if actor.IsLocal() {
		return r
	}
	for _, fault := range r.Faults {
		slog.Warn("skill proposal unreadable", "skill", fault.Skill, "proposal", fault.ID, "cause", fault.Err)
	}
	r.Faults = nil
	return r
}

func reviewFaults(name string, err error) []ReviewFault {
	var faults []ReviewFault
	for _, cause := range joinedCauses(err) {
		var unreadable *UnreadableProposalError
		switch {
		case errors.As(cause, &unreadable):
			faults = append(faults, ReviewFault{Skill: name, ID: unreadable.ID, Err: unreadable.Err})
		case errors.Is(cause, ErrUnknownSkill):
		default:
			faults = append(faults, ReviewFault{Skill: name, Err: cause})
		}
	}
	return faults
}

func joinedCauses(err error) []error {
	if err == nil {
		return nil
	}
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		return joined.Unwrap()
	}
	return []error{err}
}

// Proposal compares the proposal with the current version of the skill name.
func (d *Desk) Proposal(actor authz.Actor, name string, proposalID int) (ProposalDetail, error) {
	skill, err := d.Skill(actor, name)
	if err != nil {
		return ProposalDetail{}, err
	}
	prop, err := d.needs.Library.Proposal(name, proposalID)
	if err != nil {
		return ProposalDetail{}, veiled(actor, err)
	}
	files, checks, err := d.compared(skill, proposalID)
	if err != nil {
		return ProposalDetail{}, veiled(actor, err)
	}
	return ProposalDetail{Skill: skill, Proposal: prop, Files: files, Checks: checks}, nil
}

func (d *Desk) compared(skill Skill, proposalID int) ([]FileDiff, []string, error) {
	current, err := d.needs.Library.OpenVersion(skill.Name(), skill.Current().Number)
	if err != nil {
		return nil, nil, err
	}
	defer func() { obs.LogCleanup(current.Close()) }()
	proposed, err := d.needs.Library.OpenProposal(skill.Name(), proposalID)
	if err != nil {
		return nil, nil, err
	}
	defer func() { obs.LogCleanup(proposed.Close()) }()
	files, err := diffTrees(current.FS(), proposed.FS())
	if err != nil {
		return nil, nil, err
	}
	return files, passedChecks(skill.Name(), proposed.FS(), current.FS()), nil
}

// ProposalFile returns one file of the proposal, or an error wrapping ErrNoProposalFile.
func (d *Desk) ProposalFile(actor authz.Actor, name string, proposalID int, file string) (ProposalFile, error) {
	if _, err := d.Skill(actor, name); err != nil {
		return ProposalFile{}, err
	}
	if !fs.ValidPath(file) || file == "." {
		return ProposalFile{}, ErrNoProposalFile
	}
	content, err := d.needs.Library.OpenProposal(name, proposalID)
	if err != nil {
		return ProposalFile{}, veiled(actor, err)
	}
	defer func() { obs.LogCleanup(content.Close()) }()
	payload, err := fs.ReadFile(content.FS(), file)
	if errors.Is(err, fs.ErrNotExist) {
		return ProposalFile{}, ErrNoProposalFile
	}
	if err != nil {
		return ProposalFile{}, err
	}
	snapshot := newFileSnapshot(payload, false)
	found := ProposalFile{Binary: snapshot.binary, Bytes: snapshot.size}
	if !found.Binary {
		found.Text = snapshot.text
	}
	return found, nil
}

// Accept makes the proposal the current version of the skill name. An expected version of 0 accepts over any current version.
func (d *Desk) Accept(ctx context.Context, actor authz.Actor, name string, proposalID, expected int) (Written, error) {
	accepter, err := NewAuthor(actor.Person)
	if err != nil {
		return Written{}, err
	}
	accepted, findings, err := d.needs.Library.Accept(ctx, name, proposalID, expected, accepter, d.rightsOf(actor).change)
	return writtenOr(actor, accepted, findings, err)
}

// Refuse closes the proposal with a reason and leaves the skill name as it is.
func (d *Desk) Refuse(ctx context.Context, actor authz.Actor, name string, proposalID int, reason string) (Proposal, error) {
	refuser, err := NewAuthor(actor.Person)
	if err != nil {
		return Proposal{}, err
	}
	refused, err := d.needs.Library.Refuse(ctx, name, proposalID, refuser, reason, d.rightsOf(actor).change)
	if err != nil {
		return Proposal{}, veiled(actor, err)
	}
	return refused, nil
}
