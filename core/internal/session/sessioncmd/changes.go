package sessioncmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
)

func (n LifecycleNeeds) switchBackend(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	handoff, err := n.wantedHandoff(input.Get(paramHandoff))
	if err != nil {
		return contracts.Result{}, err
	}
	model, modelGiven := input.Lookup(paramModel)
	wanted := lifecycle.Switch{Session: name, Vendor: input.Get(paramVendor), Cmd: input.Get(paramCmd), Model: model, ModelGiven: modelGiven, Handoff: handoff}
	switched, err := n.Desk.Switch(ctx, wanted)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(n.switchedText(wanted, switched)), nil
}

func (n LifecycleNeeds) wantedHandoff(word string) (contracts.HandoffMode, error) {
	if word == "" {
		return contracts.HandoffNone, nil
	}
	mode, err := contracts.ParseHandoffMode(word)
	if err != nil {
		return "", n.invalid(paramHandoff, word, clitext.SessionHintChoice, clitext.Params{clitext.ParamChoices: clitext.Choices(HandoffWords()).Text(n.Language())})
	}
	return mode, nil
}

// HandoffWords lists the words that name a handoff mode, in the order they are offered.
func HandoffWords() []string {
	modes := contracts.HandoffModes()
	words := make([]string, 0, len(modes))
	for _, mode := range modes {
		words = append(words, string(mode))
	}
	return words
}

func (n LifecycleNeeds) switchedText(wanted lifecycle.Switch, switched lifecycle.Switched) string {
	note := n.gapNote(wanted.Session, switched.Gap, clitext.SessionApprovalsUnenforcedNow)
	switch switched.Carried {
	case lifecycle.CarriedByBackend:
		return n.text(clitext.SessionSwitchedKept, clitext.Params{clitext.ParamName: wanted.Session, clitext.ParamVendor: wanted.Vendor, clitext.ParamNote: note})
	case lifecycle.CarriedNothing:
		return n.text(clitext.SessionSwitchedNoResume, clitext.Params{clitext.ParamName: wanted.Session, clitext.ParamVendor: wanted.Vendor, clitext.ParamNote: note})
	case lifecycle.CarriedByHandoff:
		return n.handedText(clitext.SessionSwitchedResumed, wanted, note)
	case lifecycle.CarriedUnconfirmed:
	}
	return n.handedText(clitext.SessionSwitchUnconfirmed, wanted, note)
}

func (n LifecycleNeeds) handedText(key clitext.Key, wanted lifecycle.Switch, note string) string {
	return n.text(key, clitext.Params{clitext.ParamName: wanted.Session, clitext.ParamVendor: wanted.Vendor, clitext.ParamHandoff: string(wanted.Handoff), clitext.ParamNote: note})
}

func (n LifecycleNeeds) effort(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	effort := input.Get(paramEffort)
	if err := n.Desk.SetEffort(ctx, name, effort); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(n.text(clitext.SessionEffortSet, clitext.Params{clitext.ParamName: name, clitext.ParamEffort: effort})), nil
}

func (n LifecycleNeeds) setMode(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	mode := strings.TrimSpace(input.Get(paramMode))
	gap, err := n.Desk.SetApprovals(ctx, name, mode)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(n.text(clitext.SessionModeSet, clitext.Params{clitext.ParamName: name, clitext.ParamMode: mode}) + n.modeNote(name, gap)), nil
}

// HookApprovals writes the approval hook of a session whose mode changed, and returns the warning its answer adds when the session stays without it.
func (n LifecycleNeeds) HookApprovals(ctx context.Context, session string) string {
	return n.modeNote(session, n.Desk.HookApprovals(ctx, session))
}

func (n LifecycleNeeds) modeNote(session string, gap *lifecycle.ApprovalGap) string {
	if gap != nil && gap.Kind == lifecycle.Unenforced {
		return n.text(clitext.SessionModeUnenforced, clitext.Params{clitext.ParamVendor: n.Messages.BackendName(n.Language(), gap.Vendor), clitext.ParamName: session})
	}
	return n.gapNote(session, gap, clitext.SessionApprovalsUnenforcedNow)
}

type projectView struct {
	Session string `json:"session"`
	Project string `json:"project"`
	Repo    string `json:"repo"`
}

func (n LifecycleNeeds) setProject(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	session, err := n.Desk.SetProject(ctx, name, input.Get(paramProject))
	if err != nil {
		return contracts.Result{}, err
	}
	return n.joined(session, clitext.SessionProjectSet), nil
}

func (n LifecycleNeeds) openProject(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	session, err := n.Desk.OpenProject(ctx, lifecycle.Opening{
		Session:    name,
		Project:    input.Get(paramProject),
		Repository: input.Get(paramRepo),
		Base:       input.Get(paramBase),
	})
	if err != nil {
		return contracts.Result{}, n.onOption(err)
	}
	return n.joined(session, clitext.SessionProjectOpened), nil
}

func (n LifecycleNeeds) joined(session lifecycle.Session, said clitext.Key) contracts.Result {
	view := projectView{Session: session.Name, Project: session.Project, Repo: session.Repository}
	return shown(view, n.text(said, clitext.Params{clitext.ParamName: session.Name, clitext.ParamProject: session.Project}))
}
