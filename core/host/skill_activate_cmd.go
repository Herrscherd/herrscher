package host

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

const (
	skillVerbActivate = "activate"
	skillParamDefault = "default"
	skillParamWhen    = "when"
	skillParamOff     = "off"
	skillLibraryDir   = "skill-library"
)

const skillResource = contracts.Resource(skillFamily)

func skillLibraryRoot(statePath string) string {
	return filepath.Join(filepath.Dir(statePath), skillLibraryDir)
}

// SkillsHiddenReader returns the reader of the library skills the session named session must not load in dir, resolving its agent and parent from the state on every turn.
func SkillsHiddenReader(statePath, dir, session string) bridge.HiddenReader {
	return func() (map[string]bool, error) {
		live, err := state.ReadState(statePath)
		if err != nil {
			return nil, err
		}
		found, _ := live.FindSession(session)
		standings, err := skilllibrary.Standings(skilllibrary.Open(skillLibraryRoot(statePath), nil), live.SkillActivationsFor(found.Agent, found.Parent), dir)
		if standings == nil {
			return nil, err
		}
		return skilllibrary.Hidden(standings), err
	}
}

type skillActivator struct {
	cliMessages *clitext.Messages
	lang        languageSource
	store       *state.State
	libraryRoot string
}

func skillActivateLeaf(cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.LeafNode, error) {
	name, err := contracts.ParseName(skillVerbActivate)
	if err != nil {
		return contracts.LeafNode{}, err
	}
	activator := skillActivator{cliMessages: cliMessages, lang: lang, store: store, libraryRoot: skillLibraryRoot(store.Path())}
	return contracts.Leaf(name, contracts.EffectAdmin, activator.run).
		Role(contracts.RoleOwner).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(skillResource).HumanDecides(cli.AlwaysHuman).
		ValueParam(paramName, clitext.CmdParamSkillName, false).
		ValueParam(paramAgent, clitext.CmdParamSkillAgent, false).
		Param(skillParamDefault, clitext.CmdParamSkillDefault, false).
		ValueParam(skillParamWhen, clitext.CmdParamSkillWhen, false).
		Param(skillParamOff, clitext.CmdParamSkillOff, false), nil
}

type skillActivationReport struct {
	Name             string `json:"name"`
	Agent            string `json:"agent,omitempty"`
	Default          bool   `json:"default"`
	Condition        string `json:"condition,omitempty"`
	Active           bool   `json:"active"`
	NoLongerInherits bool   `json:"no_longer_inherits"`
}

func (a skillActivator) run(_ context.Context, input contracts.Input) (contracts.Result, error) {
	report, err := a.activate(input)
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Rendered(report, report.text), nil
}

func (a skillActivator) activate(input contracts.Input) (skillActivationReport, error) {
	name := strings.TrimSpace(cli.FirstOperand(input.Get(paramName), input.Rest))
	if name == "" {
		return skillActivationReport{}, a.fail(nil, clitext.SkillErrNoName, nil)
	}
	agentName := strings.TrimSpace(input.Get(paramAgent))
	if (agentName != "") == input.Bool(skillParamDefault) {
		return skillActivationReport{}, a.fail(nil, clitext.SkillErrScope, nil)
	}
	off := input.Bool(skillParamOff)
	when := strings.TrimSpace(input.Get(skillParamWhen))
	if off && when != "" {
		return skillActivationReport{}, a.fail(nil, clitext.SkillErrWhenOff, nil)
	}
	if agentName != "" {
		if _, ok := agent.NewStore(DefaultAgentsRoot()).Get(agentName); !ok {
			return skillActivationReport{}, &UnknownError{Kind: kindAgent, Name: agentName}
		}
	}
	if !off || !a.inSet(agentName, name) {
		if err := a.checkLibrary(name); err != nil {
			return skillActivationReport{}, err
		}
	}
	activation, err := state.NewSkillActivation(name, when)
	if err != nil {
		return skillActivationReport{}, a.fail(err, clitext.SkillErrCondition, clitext.Params{clitext.ParamWhen: when})
	}
	var emptied bool
	if agentName != "" {
		emptied, err = a.store.SetSkillAgentUse(agentName, activation, !off)
	} else {
		err = a.store.SetSkillDefaultUse(activation, !off)
	}
	if err != nil {
		return skillActivationReport{}, err
	}
	return skillActivationReport{Name: activation.Name, Agent: agentName, Default: agentName == "", Condition: activation.Condition, Active: !off, NoLongerInherits: emptied}, nil
}

func (a skillActivator) inSet(agentName, name string) bool {
	if agentName != "" {
		return a.store.SkillAgentUseHas(agentName, name)
	}
	return a.store.SkillDefaultUseHas(name)
}

func (a skillActivator) checkLibrary(name string) error {
	_, err := skilllibrary.Open(a.libraryRoot, nil).Get(name)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, skilllibrary.ErrInvalidName):
		return a.fail(err, clitext.SkillErrName, clitext.Params{clitext.ParamName: name})
	case errors.Is(err, skilllibrary.ErrUnknownSkill):
		return a.fail(err, clitext.SkillErrUnknown, clitext.Params{clitext.ParamName: name})
	default:
		return a.fail(err, clitext.SkillErrLibrary, clitext.Params{clitext.ParamName: name})
	}
}

func (r skillActivationReport) text(messages *clitext.Messages, lang i18n.Language) (string, error) {
	return messages.For(lang).Render(r.key(), r.params())
}

func (r skillActivationReport) params() clitext.Params {
	params := clitext.Params{clitext.ParamName: r.Name}
	if r.Agent != "" {
		params[clitext.ParamAgent] = r.Agent
	}
	if r.Condition != "" {
		params[clitext.ParamWhen] = r.Condition
	}
	return params
}

func (r skillActivationReport) key() clitext.Key {
	scoped := r.Agent != ""
	switch {
	case scoped && !r.Active && r.NoLongerInherits:
		return clitext.SkillOffAgentEmpty
	case scoped && !r.Active:
		return clitext.SkillOffAgent
	case scoped && r.Condition != "":
		return clitext.SkillOnAgentWhen
	case scoped:
		return clitext.SkillOnAgent
	case !r.Active:
		return clitext.SkillOffDefault
	case r.Condition != "":
		return clitext.SkillOnDefaultWhen
	default:
		return clitext.SkillOnDefault
	}
}

func (a skillActivator) fail(cause error, key clitext.Key, params clitext.Params) error {
	return a.cliMessages.Failure(i18n.Resolve(a.lang()), cause, key, params)
}
