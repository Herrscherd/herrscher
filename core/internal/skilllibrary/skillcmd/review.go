package skillcmd

import (
	"context"
	"errors"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

type proposalView struct {
	ID      int       `json:"id"`
	Base    int       `json:"base"`
	Author  string    `json:"author"`
	At      time.Time `json:"at"`
	Note    string    `json:"note"`
	Origin  string    `json:"origin"`
	Session string    `json:"session,omitempty"`
	Agent   string    `json:"agent,omitempty"`
	Follow  int       `json:"follow,omitempty"`
	Commit  string    `json:"commit,omitempty"`
	Status  string    `json:"status"`
	Decider string    `json:"decider,omitempty"`
	Reason  string    `json:"reason,omitempty"`
	Version int       `json:"version,omitempty"`
}

type unreadableView struct {
	Skill string `json:"skill"`
	ID    int    `json:"id,omitempty"`
}

type pendingView struct {
	proposalView

	Skill string `json:"skill"`
}

type reviewView struct {
	Proposals  []pendingView    `json:"proposals"`
	Unreadable []unreadableView `json:"unreadable"`
}

type proposalDetailView struct {
	proposalView

	Skill   string         `json:"skill"`
	Current int            `json:"current"`
	Files   []fileDiffView `json:"files"`
	Checks  []string       `json:"checks"`
}

type proposalFileView struct {
	Skill  string `json:"skill"`
	ID     int    `json:"id"`
	File   string `json:"file"`
	Binary bool   `json:"binary"`
	Bytes  int    `json:"bytes"`
	Text   string `json:"text,omitempty"`
}

type decisionView struct {
	Name     string        `json:"name"`
	ID       int           `json:"id"`
	Base     int           `json:"base"`
	Version  int           `json:"version,omitempty"`
	Findings []findingView `json:"findings"`
}

func proposalViewOf(prop skilllibrary.Proposal) proposalView {
	view := proposalView{
		ID:      prop.ID,
		Base:    prop.Base,
		Author:  prop.Author.Person(),
		At:      prop.At,
		Note:    prop.Note,
		Origin:  string(prop.Origin),
		Session: prop.Session,
		Agent:   prop.Agent,
		Follow:  prop.Follow,
		Commit:  prop.Commit,
		Status:  string(prop.Status),
		Reason:  prop.Reason,
		Version: prop.Version,
	}
	if prop.Decider != nil {
		view.Decider = prop.Decider.Person()
	}
	return view
}

func originOf(ctx context.Context) skilllibrary.Origin {
	if authz.PrincipalFrom(ctx).Session != "" {
		return skilllibrary.OriginAgent
	}
	return skilllibrary.OriginPerson
}

func (c commands) senderOf(ctx context.Context) (skilllibrary.Sender, error) {
	session := authz.PrincipalFrom(ctx).Session
	if session == "" {
		return skilllibrary.Sender{}, nil
	}
	agent, err := c.Sessions.AgentOf(session)
	if err != nil {
		return skilllibrary.Sender{}, err
	}
	return skilllibrary.Sender{Session: session, Agent: agent}, nil
}

func (c commands) propose(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, actor, err := c.nameAndWriter(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	content, release, err := c.contentOf(ctx, actor, input)
	if err != nil {
		return contracts.Result{}, err
	}
	defer func() { obs.LogCleanup(release()) }()
	sender, err := c.senderOf(ctx)
	if err != nil {
		return contracts.Result{}, c.storageFault(name, err)
	}
	submitted, err := c.Desk.Propose(ctx, actor, skilllibrary.Submission{Skill: name, Origin: originOf(ctx), Sender: sender, Content: content, Note: input.Get(paramNote)})
	if err != nil {
		return contracts.Result{}, c.proposalFault(name, 0, err)
	}
	prop := submitted.Proposal
	view := decisionView{Name: name, ID: prop.ID, Base: prop.Base, Findings: findingViews(submitted.Findings)}
	params := clitext.Params{clitext.ParamName: name, clitext.ParamID: prop.ID}
	return c.confirmed(clitext.HostSkillLibProposed, params, view.Findings, view), nil
}

func (c commands) proposals(ctx context.Context, input command.Input) (contracts.Result, error) {
	review, err := c.reviewFor(c.reader(ctx), cli.FirstOperand("", input.Rest))
	if err != nil {
		return contracts.Result{}, err
	}
	var view reviewView
	for index := range review.Pending {
		pending := &review.Pending[index]
		view.Proposals = append(view.Proposals, pendingView{Skill: pending.Skill, proposalView: proposalViewOf(pending.Proposal)})
	}
	for _, fault := range review.Faults {
		view.Unreadable = append(view.Unreadable, unreadableView{Skill: fault.Skill, ID: fault.ID})
	}
	lang := c.Language()
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.reviewText(lang, view), nil
	}), nil
}

func (c commands) reviewFor(actor authz.Actor, name string) (skilllibrary.Review, error) {
	if name == "" {
		review, err := c.Desk.Review(actor)
		if err != nil {
			return skilllibrary.Review{}, c.storageFault("", err)
		}
		return review, nil
	}
	review, err := c.Desk.ReviewOf(actor, name)
	if err != nil {
		return skilllibrary.Review{}, c.fault(name, 0, err)
	}
	return review, nil
}

func (c commands) reviewText(lang i18n.Language, view reviewView) string {
	if len(view.Proposals) == 0 && len(view.Unreadable) == 0 {
		return c.escapedText(lang, clitext.HostSkillLibNoProposals, nil)
	}
	lines := make([]string, 0, len(view.Proposals)+len(view.Unreadable))
	for index := range view.Proposals {
		pending := &view.Proposals[index]
		lines = append(lines, c.escapedText(lang, clitext.HostSkillLibProposalRow, clitext.Params{
			clitext.ParamName:    pending.Skill,
			clitext.ParamID:      pending.ID,
			clitext.ParamVersion: pending.Base,
			clitext.ParamAuthor:  pending.Author,
			clitext.ParamWhen:    pending.At.Format(timeLayout),
			clitext.ParamNote:    pending.Note,
		}))
		if pending.Origin == string(skilllibrary.OriginRepo) {
			lines = append(lines, c.escapedText(lang, clitext.HostSkillLibProposalFromRepo, clitext.Params{clitext.ParamCommit: pending.Commit}))
		}
	}
	for _, fault := range view.Unreadable {
		lines = append(lines, c.unreadableText(lang, fault))
	}
	return strings.Join(lines, "\n")
}

func (c commands) unreadableText(lang i18n.Language, fault unreadableView) string {
	if fault.ID == 0 {
		return c.escapedText(lang, clitext.HostSkillLibSkillUnreadable, clitext.Params{clitext.ParamName: fault.Skill})
	}
	return c.escapedText(lang, clitext.HostSkillLibProposalUnreadable, clitext.Params{clitext.ParamName: fault.Skill, clitext.ParamID: fault.ID})
}

func (c commands) proposal(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, proposalID, err := c.nameAndProposal(input)
	if err != nil {
		return contracts.Result{}, err
	}
	actor := c.reader(ctx)
	if file := input.Get(paramFile); file != "" {
		return c.proposalFile(actor, name, proposalID, file)
	}
	detail, err := c.Desk.Proposal(actor, name, proposalID)
	if err != nil {
		return contracts.Result{}, c.proposalFault(name, proposalID, err)
	}
	view := proposalDetailView{
		Skill:        name,
		Current:      detail.Skill.Current().Number,
		Files:        fileDiffViews(detail.Files),
		Checks:       detail.Checks,
		proposalView: proposalViewOf(detail.Proposal),
	}
	lang := c.Language()
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.proposalText(lang, view), nil
	}), nil
}

func (c commands) proposalFile(actor authz.Actor, name string, proposalID int, file string) (contracts.Result, error) {
	found, err := c.Desk.ProposalFile(actor, name, proposalID, file)
	if errors.Is(err, skilllibrary.ErrNoProposalFile) {
		return contracts.Result{}, c.failure(err, clitext.HostFaultSkillProposalFile, clitext.Params{clitext.ParamName: name, clitext.ParamID: proposalID, clitext.ParamFile: file})
	}
	if err != nil {
		return contracts.Result{}, c.proposalFault(name, proposalID, err)
	}
	view := proposalFileView{Skill: name, ID: proposalID, File: file, Binary: found.Binary, Bytes: found.Bytes, Text: found.Text}
	lang := c.Language()
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		if view.Binary {
			return c.escapedText(lang, clitext.HostSkillLibFileBinaryOnly, clitext.Params{clitext.ParamFile: view.File, clitext.ParamBytes: view.Bytes}), nil
		}
		return escapedLines(view.Text), nil
	}), nil
}

func (c commands) proposalText(lang i18n.Language, view proposalDetailView) string {
	lines := []string{c.escapedText(lang, clitext.HostSkillLibProposalHeader, clitext.Params{
		clitext.ParamName:    view.Skill,
		clitext.ParamID:      view.ID,
		clitext.ParamAuthor:  view.Author,
		clitext.ParamWhen:    view.At.Format(timeLayout),
		clitext.ParamVersion: view.Base,
		clitext.ParamCurrent: view.Current,
		clitext.ParamStatus:  view.Status,
	})}
	if view.Note != "" {
		lines = append(lines, c.escapedText(lang, clitext.HostSkillLibProposalNote, clitext.Params{clitext.ParamNote: view.Note}))
	}
	if view.Decider != "" {
		lines = append(lines, c.escapedText(lang, clitext.HostSkillLibProposalDecision, clitext.Params{clitext.ParamStatus: view.Status, clitext.ParamAuthor: view.Decider}))
	}
	if view.Origin == string(skilllibrary.OriginRepo) {
		lines = append(lines, c.escapedText(lang, clitext.HostSkillLibProposalFromRepo, clitext.Params{clitext.ParamCommit: view.Commit}))
	}
	if view.Reason != "" {
		lines = append(lines, c.escapedText(lang, clitext.HostSkillLibProposalReason, clitext.Params{clitext.ParamReason: view.Reason}))
	}
	for index := range view.Files {
		lines = append(lines, "")
		lines = append(lines, c.fileDiffText(lang, &view.Files[index])...)
	}
	return strings.Join(lines, "\n")
}

func (c commands) accept(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, proposalID, err := c.nameAndProposal(input)
	if err != nil {
		return contracts.Result{}, err
	}
	actor, err := c.writer(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	expected, err := c.expectedOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	accepted, err := c.Desk.Accept(ctx, actor, name, proposalID, expected)
	if err != nil {
		return contracts.Result{}, c.proposalFault(name, proposalID, err)
	}
	view := decisionView{Name: name, ID: proposalID, Version: accepted.Skill.Current().Number, Findings: findingViews(accepted.Findings)}
	params := clitext.Params{clitext.ParamName: name, clitext.ParamID: proposalID, clitext.ParamVersion: view.Version}
	return c.confirmed(clitext.HostSkillLibAccepted, params, view.Findings, view), nil
}

func (c commands) refuse(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, proposalID, err := c.nameAndProposal(input)
	if err != nil {
		return contracts.Result{}, err
	}
	actor, err := c.writer(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	refused, err := c.Desk.Refuse(ctx, actor, name, proposalID, input.Get(paramReason))
	if err != nil {
		return contracts.Result{}, c.proposalFault(name, proposalID, err)
	}
	view := decisionView{Name: name, ID: refused.ID, Base: refused.Base, Findings: []findingView{}}
	params := clitext.Params{clitext.ParamName: name, clitext.ParamID: refused.ID}
	return c.confirmed(clitext.HostSkillLibRefused, params, view.Findings, view), nil
}
