package skilllibrary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

// Limits on the proposals open at once on one skill.
const (
	proposalsDir       = "proposals"
	proposalRecordFile = "proposal.json"
	MaxOpenProposals   = 20
	MaxOpenPerAuthor   = 5
)

// Origin is how a proposal came to the library: from an agent of a session, or from a person.
type Origin string

// The origins a proposal can have.
const (
	OriginAgent  Origin = "agent"
	OriginPerson Origin = "person"
	OriginRepo   Origin = "repo"
)

func (o Origin) valid() bool {
	return o == OriginAgent || o == OriginPerson || o == OriginRepo
}

// ProposalStatus is where a proposal stands: open until someone accepts or refuses it.
type ProposalStatus string

// The statuses a proposal can hold.
const (
	StatusOpen     ProposalStatus = "open"
	StatusAccepted ProposalStatus = "accepted"
	StatusRefused  ProposalStatus = "refused"
)

func (s ProposalStatus) valid() bool {
	return s == StatusOpen || s == StatusAccepted || s == StatusRefused
}

// Proposal is a complete content offered beside a skill, recorded under the skill until it is accepted or refused.
type Proposal struct {
	ID        int            `json:"id"`
	Base      int            `json:"base"`
	Author    Author         `json:"author"`
	At        time.Time      `json:"at"`
	Digest    string         `json:"digest"`
	Note      string         `json:"note,omitempty"`
	Origin    Origin         `json:"origin"`
	Follow    int            `json:"follow,omitempty"`
	Commit    string         `json:"commit,omitempty"`
	Session   string         `json:"session,omitempty"`
	Agent     string         `json:"agent,omitempty"`
	Status    ProposalStatus `json:"status"`
	Decider   *Author        `json:"decider,omitempty"`
	DecidedAt time.Time      `json:"decided_at,omitzero"`
	Decision  int            `json:"decision,omitempty"`
	Reason    string         `json:"reason,omitempty"`
	Version   int            `json:"version,omitempty"`
}

func (p Proposal) check(proposalID int) error {
	if p.ID != proposalID || p.Base < 1 || p.Digest == "" || !p.Origin.valid() || !p.Status.valid() || p.Author.check() != nil {
		return errProposalShape
	}
	if err := p.checkFollowLink(); err != nil {
		return err
	}
	if err := p.checkSender(); err != nil {
		return err
	}
	return p.checkDecision()
}

func (p Proposal) checkSender() error {
	fromAgent := p.Origin == OriginAgent
	if !fromAgent && (p.Session != "" || p.Agent != "") || p.Agent != "" && p.Session == "" {
		return errProposalShape
	}
	return nil
}

func (p Proposal) checkFollowLink() error {
	repoLinked := p.Follow > 0 && p.Commit != ""
	if p.Origin == OriginRepo && !repoLinked || p.Origin != OriginRepo && (p.Follow != 0 || p.Commit != "") {
		return errProposalShape
	}
	return nil
}

func (p Proposal) checkDecision() error {
	switch p.Status {
	case StatusOpen:
		if p.Decider != nil {
			return errProposalShape
		}
	case StatusAccepted:
		if p.Decider == nil || p.Decision < 1 || p.Version < 1 {
			return errProposalShape
		}
	case StatusRefused:
		if p.Decider == nil || p.Decision < 1 {
			return errProposalShape
		}
	}
	return nil
}

// Errors reported by the proposals of a skill.
var (
	ErrUnknownProposal  = errors.New("no such proposal on this skill")
	ErrProposalClosed   = errors.New("the proposal is no longer open")
	ErrTooManyProposals = errors.New("too many open proposals")
	ErrMissingContent   = errors.New("a proposal recorded in proposal.json has no content in the library")
	ErrInvalidOrigin    = errors.New("the origin must be agent or person")
	ErrInvalidSender    = errors.New("only a proposal of an agent names its session, and an agent needs its session")
	errProposalShape    = errors.New("proposal.json does not describe its directory")
)

func proposalsOf(name string) string {
	return path.Join(name, proposalsDir)
}

func proposalPath(name string, proposalID int) string {
	return path.Join(proposalsOf(name), strconv.Itoa(proposalID))
}

func proposalContentDir(name string, proposalID int) string {
	return path.Join(proposalPath(name, proposalID), contentDir)
}

// UnreadableProposalError reports a proposal of a skill whose directory cannot be read as a proposal.
type UnreadableProposalError struct {
	Skill string
	ID    int
	Err   error
}

func (e *UnreadableProposalError) Error() string {
	return fmt.Sprintf("%s proposal %d: %v", e.Skill, e.ID, e.Err)
}

func (e *UnreadableProposalError) Unwrap() error {
	return e.Err
}

func loadProposal(root *os.Root, name string, proposalID int) (Proposal, error) {
	payload, err := root.ReadFile(path.Join(proposalPath(name, proposalID), proposalRecordFile))
	if errors.Is(err, fs.ErrNotExist) {
		return Proposal{}, fmt.Errorf("%s proposal %d: %w", name, proposalID, ErrUnknownProposal)
	}
	if err != nil {
		return Proposal{}, err
	}
	var prop Proposal
	if err := json.Unmarshal(payload, &prop); err != nil {
		return Proposal{}, &CorruptError{Skill: name, Err: fmt.Errorf("proposal %d: %w", proposalID, err)}
	}
	if err := prop.check(proposalID); err != nil {
		return Proposal{}, &CorruptError{Skill: name, Err: fmt.Errorf("proposal %d: %w", proposalID, err)}
	}
	return prop, nil
}

func writeProposalRecord(root *os.Root, dir string, prop Proposal) error {
	payload, err := json.MarshalIndent(prop, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteIn(root, path.Join(dir, proposalRecordFile), append(payload, '\n'), fileMode)
}

func proposalIDs(root *os.Root, name string) ([]int, error) {
	entries, err := fs.ReadDir(root.FS(), proposalsOf(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []int
	for _, entry := range entries {
		proposalID, convErr := strconv.Atoi(entry.Name())
		if convErr == nil && proposalID > 0 && entry.IsDir() {
			ids = append(ids, proposalID)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

func nextProposalID(root *os.Root, name string) (int, error) {
	ids, err := proposalIDs(root, name)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 1, nil
	}
	return ids[len(ids)-1] + 1, nil
}

func proposalGone(root *os.Root, name string, proposalID int) bool {
	_, err := root.Lstat(proposalPath(name, proposalID))
	return errors.Is(err, fs.ErrNotExist)
}

func readProposals(root *os.Root, name string) ([]Proposal, []error) {
	ids, err := proposalIDs(root, name)
	if err != nil {
		return nil, []error{err}
	}
	var found []Proposal
	var unreadable []error
	for _, proposalID := range ids {
		prop, loadErr := loadProposal(root, name, proposalID)
		if loadErr != nil && proposalGone(root, name, proposalID) {
			continue
		}
		if loadErr != nil {
			unreadable = append(unreadable, &UnreadableProposalError{Skill: name, ID: proposalID, Err: loadErr})
			continue
		}
		found = append(found, prop)
	}
	return found, unreadable
}

func checkProposalLimits(found []Proposal, author Author) error {
	var open, mine int
	for index := range found {
		if found[index].Status != StatusOpen {
			continue
		}
		open++
		if found[index].Author == author {
			mine++
		}
	}
	if open >= MaxOpenProposals {
		return fmt.Errorf("%d open proposals on this skill: %w", MaxOpenProposals, ErrTooManyProposals)
	}
	if mine >= MaxOpenPerAuthor {
		return fmt.Errorf("%d open proposals from this author on this skill: %w", MaxOpenPerAuthor, ErrTooManyProposals)
	}
	return nil
}

// Propose records content as a proposal beside the skill, without touching its current version, and returns the proposal as written.
func (l *Library) Propose(ctx context.Context, name string, author Author, origin Origin, sender Sender, content fs.FS, note string, permit Permit) (Proposal, []skills.Finding, error) {
	if err := checkName(name); err != nil {
		return Proposal{}, nil, err
	}
	if err := author.check(); err != nil {
		return Proposal{}, nil, err
	}
	if !origin.valid() || origin == OriginRepo {
		return Proposal{}, nil, ErrInvalidOrigin
	}
	link := Proposal{Origin: origin, Session: sender.Session, Agent: sender.Agent}
	if err := link.checkSender(); err != nil {
		return Proposal{}, nil, ErrInvalidSender
	}
	if err := checkNote(note); err != nil {
		return Proposal{}, nil, err
	}
	var out proposalOutcome
	request := proposeRequest{name: name, author: author, link: link, content: content, note: note, permit: permit}
	if err := l.mutate(ctx, l.proposeChange(ctx, request, &out)); err != nil {
		return Proposal{}, nil, err
	}
	return out.proposal, out.notices, nil
}

// ProposeFromRepo records content taken from followed repository follow at commit as the proposal of the skill. It replaces the open proposal that the same repository left on this skill, so proposals never stack.
func (l *Library) ProposeFromRepo(ctx context.Context, name string, author Author, follow int, commit string, content fs.FS, note string, permit Permit) (Proposal, []skills.Finding, error) {
	if err := checkName(name); err != nil {
		return Proposal{}, nil, err
	}
	if follow <= 0 || commit == "" {
		return Proposal{}, nil, fmt.Errorf("%s: %w", name, ErrInvalidOrigin)
	}
	if err := author.check(); err != nil {
		return Proposal{}, nil, err
	}
	if err := checkNote(note); err != nil {
		return Proposal{}, nil, err
	}
	var out proposalOutcome
	link := Proposal{Origin: OriginRepo, Follow: follow, Commit: commit}
	request := proposeRequest{name: name, author: author, link: link, content: content, note: note, permit: permit}
	if err := l.mutate(ctx, l.proposeChange(ctx, request, &out)); err != nil {
		return Proposal{}, nil, err
	}
	return out.proposal, out.notices, nil
}

type proposalOutcome struct {
	proposal Proposal
	skill    Skill
	notices  []skills.Finding
}

type proposeRequest struct {
	name    string
	author  Author
	link    Proposal
	content fs.FS
	note    string
	permit  Permit
}

func (l *Library) proposeChange(ctx context.Context, request proposeRequest, out *proposalOutcome) func(root *os.Root) error {
	return func(root *os.Root) error {
		rec, err := loadRecord(root, request.name)
		if err != nil {
			return err
		}
		if refusal := checkProposable(rec, request.name, request.permit); refusal != nil {
			return refusal
		}
		existing, _ := readProposals(root, request.name)
		existing = slices.DeleteFunc(existing, func(prop Proposal) bool { return replacedBy(prop, request.link) })
		if err = checkProposalLimits(existing, request.author); err != nil {
			return fmt.Errorf("%s: %w", request.name, err)
		}
		proposalID, err := nextProposalID(root, request.name)
		if err != nil {
			return err
		}
		return l.stageAndCommit(ctx, root, request, rec, proposalID, out)
	}
}

func (l *Library) stageAndCommit(ctx context.Context, root *os.Root, request proposeRequest, rec record, proposalID int, out *proposalOutcome) error {
	scratch, cleanup, err := atomicfile.MakeScratchInContext(ctx, root, proposalsOf(request.name), scratchPrefix)
	if err != nil {
		return err
	}
	defer cleanup()
	dir := path.Join(proposalsOf(request.name), filepath.Base(scratch))
	ins, err := stageProposal(root, dir, request.name, request.content, rec.current())
	if err != nil {
		return err
	}
	link := request.link
	out.proposal = Proposal{ID: proposalID, Base: rec.current().Number, Author: request.author, At: l.now().UTC(), Digest: ins.digest, Note: request.note, Origin: link.Origin, Follow: link.Follow, Commit: link.Commit, Session: link.Session, Agent: link.Agent, Status: StatusOpen}
	out.notices = ins.notices
	if link.Origin == OriginRepo {
		if err := withdrawReplaced(root, request.name, link); err != nil {
			return err
		}
	}
	return commitProposal(root, dir, request.name, proposalID, out.proposal)
}

func replacedBy(prop, link Proposal) bool {
	return link.Origin == OriginRepo && prop.Origin == OriginRepo && prop.Status == StatusOpen
}

// WithdrawRepoProposals withdraws every open proposal that a followed repository left on the skill called name, once the repository holds the version the skill already has.
func (l *Library) WithdrawRepoProposals(ctx context.Context, name string, permit Permit) error {
	if err := checkName(name); err != nil {
		return err
	}
	return l.mutate(ctx, func(root *os.Root) error {
		rec, err := loadRecord(root, name)
		if err != nil {
			return err
		}
		if refusal := checkProposable(rec, name, permit); refusal != nil {
			return refusal
		}
		return withdrawReplaced(root, name, Proposal{Origin: OriginRepo})
	})
}

func withdrawReplaced(root *os.Root, name string, link Proposal) error {
	existing, unreadable := readProposals(root, name)
	if len(unreadable) > 0 {
		return errors.Join(unreadable...)
	}
	for index := range existing {
		if replacedBy(existing[index], link) {
			if err := root.RemoveAll(proposalPath(name, existing[index].ID)); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkProposable(rec record, name string, permit Permit) error {
	if refusal := permit.allow(rec.skill()); refusal != nil {
		return refusal
	}
	if rec.Source == SourcePlugin {
		return fmt.Errorf("%s: %w", name, ErrReadOnly)
	}
	return nil
}

func stageProposal(root *os.Root, dir, name string, content fs.FS, current Version) (inspection, error) {
	return stageVersionDir(root, dir, name, content, func(ins inspection) error {
		if ins.digest == current.Digest {
			return ErrSameContent
		}
		return nil
	})
}

func commitProposal(root *os.Root, dir, name string, proposalID int, prop Proposal) error {
	if err := writeProposalRecord(root, dir, prop); err != nil {
		return err
	}
	return root.Rename(dir, proposalPath(name, proposalID))
}

// Proposals returns the readable proposals of the skill sorted by id, and joins a CorruptError for each unreadable one.
func (l *Library) Proposals(name string) ([]Proposal, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	var found []Proposal
	err := withRoot(l.dir, func(root *os.Root) error {
		if _, err := loadRecord(root, name); err != nil {
			return err
		}
		var unreadable []error
		found, unreadable = readProposals(root, name)
		return errors.Join(unreadable...)
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", name, ErrUnknownSkill)
	}
	return found, err
}

// Proposal returns the proposal id of the skill, or an error wrapping ErrUnknownProposal.
func (l *Library) Proposal(name string, proposalID int) (Proposal, error) {
	if err := checkName(name); err != nil {
		return Proposal{}, err
	}
	var prop Proposal
	err := withRoot(l.dir, func(root *os.Root) error {
		if _, err := loadRecord(root, name); err != nil {
			return err
		}
		var loadErr error
		prop, loadErr = loadProposal(root, name, proposalID)
		return loadErr
	})
	if errors.Is(err, fs.ErrNotExist) {
		return Proposal{}, fmt.Errorf("%s: %w", name, ErrUnknownSkill)
	}
	return prop, err
}

// OpenProposal opens the content of proposal id read-only, until its Close.
func (l *Library) OpenProposal(name string, proposalID int) (*Content, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	var content *os.Root
	err := withRoot(l.dir, func(root *os.Root) error {
		if _, err := loadProposal(root, name, proposalID); err != nil {
			return err
		}
		var openErr error
		content, openErr = openProposalContent(root, name, proposalID)
		return openErr
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", name, ErrUnknownSkill)
	}
	if err != nil {
		return nil, err
	}
	return &Content{root: content}, nil
}

func openProposalContent(root *os.Root, name string, proposalID int) (*os.Root, error) {
	dir, err := root.OpenRoot(proposalContentDir(name, proposalID))
	if err != nil && proposalGone(root, name, proposalID) {
		return nil, fmt.Errorf("%s proposal %d: %w", name, proposalID, ErrUnknownProposal)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, &CorruptError{Skill: name, Err: fmt.Errorf("proposal %d: %w", proposalID, ErrMissingContent)}
	}
	return dir, err
}

// Accept makes a version of the proposal id, provided the skill is still at version expected (0 meaning the base of the proposal), and returns the skill as written.
func (l *Library) Accept(ctx context.Context, name string, proposalID, expected int, accepter Author, permit Permit) (Skill, []skills.Finding, error) {
	if err := checkName(name); err != nil {
		return Skill{}, nil, err
	}
	if err := accepter.check(); err != nil {
		return Skill{}, nil, err
	}
	var out proposalOutcome
	if err := l.mutate(ctx, l.acceptChange(ctx, name, proposalID, expected, accepter, permit, &out)); err != nil {
		return Skill{}, nil, err
	}
	return out.skill, out.notices, nil
}

func (l *Library) acceptChange(ctx context.Context, name string, proposalID, expected int, accepter Author, permit Permit, out *proposalOutcome) func(root *os.Root) error {
	return func(root *os.Root) error {
		rec, err := loadRecord(root, name)
		if err != nil {
			return err
		}
		if refusal := permitAcceptance(rec, name, permit); refusal != nil {
			return refusal
		}
		prop, err := proposalToDecide(root, name, proposalID)
		if err != nil {
			return err
		}
		current := rec.current()
		if mismatch := checkExpectedVersion(name, prop, expected, current.Number); mismatch != nil {
			return mismatch
		}
		ins, err := writeAcceptedVersion(ctx, root, name, proposalID, prop, current)
		if err != nil {
			return err
		}
		out.skill, err = l.recordAcceptance(root, rec, prop, accepter, ins)
		if err != nil {
			return err
		}
		out.notices = ins.notices
		retireDecided(root, name)
		return nil
	}
}

func permitAcceptance(rec record, name string, permit Permit) error {
	if refusal := permit.allow(rec.skill()); refusal != nil {
		return refusal
	}
	if rec.Source == SourcePlugin {
		return fmt.Errorf("%s: %w", name, ErrReadOnly)
	}
	return nil
}

func checkExpectedVersion(name string, prop Proposal, expected, current int) error {
	if expected == 0 {
		expected = prop.Base
	}
	if expected != current {
		return &VersionMovedError{Skill: name, Expected: expected, Current: current}
	}
	return nil
}

func writeAcceptedVersion(ctx context.Context, root *os.Root, name string, proposalID int, prop Proposal, current Version) (inspection, error) {
	source, err := openProposalContent(root, name, proposalID)
	if err != nil {
		return inspection{}, err
	}
	ins, err := writeVersion(ctx, root, name, current.Number+1, source.FS(), func(ins inspection) error {
		if ins.digest != prop.Digest {
			return &CorruptError{Skill: name, Err: fmt.Errorf("proposal %d: %w", proposalID, ErrDigestMismatch)}
		}
		if ins.digest == current.Digest {
			return ErrSameContent
		}
		return nil
	})
	if closeErr := source.Close(); err == nil {
		err = closeErr
	}
	return ins, err
}

func (l *Library) recordAcceptance(root *os.Root, rec record, prop Proposal, accepter Author, ins inspection) (Skill, error) {
	number := rec.current().Number + 1
	decidedAt := l.now().UTC()
	rec.Versions = append(rec.Versions, Version{Number: number, Author: prop.Author, At: decidedAt, Digest: ins.digest, Note: prop.Note, Proposal: prop.ID, AcceptedBy: &accepter})
	if err := writeRecord(root, rec); err != nil {
		return Skill{}, err
	}
	prop.Status, prop.Decider, prop.DecidedAt, prop.Version = StatusAccepted, &accepter, decidedAt, number
	if err := writeProposalRecord(root, proposalPath(rec.Name, prop.ID), prop); err != nil {
		return Skill{}, &PartialAcceptanceError{Skill: rec.Name, ProposalID: prop.ID, Version: number, Err: err}
	}
	return rec.skill(), nil
}

// Refuse closes the open proposal id without changing the skill, and returns the proposal as written.
func (l *Library) Refuse(ctx context.Context, name string, proposalID int, refuser Author, reason string, permit Permit) (Proposal, error) {
	if err := checkName(name); err != nil {
		return Proposal{}, err
	}
	if err := refuser.check(); err != nil {
		return Proposal{}, err
	}
	if err := checkNote(reason); err != nil {
		return Proposal{}, err
	}
	var out proposalOutcome
	if err := l.mutate(ctx, l.refuseChange(name, proposalID, refuser, reason, permit, &out)); err != nil {
		return Proposal{}, err
	}
	return out.proposal, nil
}

func (l *Library) refuseChange(name string, proposalID int, refuser Author, reason string, permit Permit, out *proposalOutcome) func(root *os.Root) error {
	return func(root *os.Root) error {
		rec, err := loadRecord(root, name)
		if err != nil {
			return err
		}
		if refusal := permit.allow(rec.skill()); refusal != nil {
			return refusal
		}
		prop, err := proposalToDecide(root, name, proposalID)
		if err != nil {
			return err
		}
		prop.Status, prop.Decider, prop.DecidedAt, prop.Reason = StatusRefused, &refuser, l.now().UTC(), reason
		if err := writeProposalRecord(root, proposalPath(name, prop.ID), prop); err != nil {
			return err
		}
		out.proposal = prop
		retireDecided(root, name)
		return nil
	}
}

func proposalToDecide(root *os.Root, name string, proposalID int) (Proposal, error) {
	prop, err := loadProposal(root, name, proposalID)
	if err != nil {
		return Proposal{}, err
	}
	if prop.Status != StatusOpen {
		return Proposal{}, fmt.Errorf("%s proposal %d: %w", name, proposalID, ErrProposalClosed)
	}
	prop.Decision, err = nextDecision(root, name)
	return prop, err
}
