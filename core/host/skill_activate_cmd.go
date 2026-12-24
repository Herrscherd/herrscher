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
		Role(contracts.RoleOwner).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(skillResource).HumanDecides(alwaysHuman).
		ValueParam(paramName, clitext.CmdParamSkillName, false).
		ValueParam(paramAgent, clitext.CmdParamSkillAgent, false).
		Param(skillParamDefault, clitext.CmdParamSkillDefault, false).
		ValueParam(skillParamWhen, clitext.CmdParamSkillWhen, false).
		Param(skillParamOff, clitext.CmdParamSkillOff, false), nil
}

func (a skillActivator) run(_ context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(a.activate(input))
}

func (a skillActivator) activate(input contracts.Input) (string, error) {
	name := strings.TrimSpace(firstOf(input.Get(paramName), input.Rest))
	if name == "" {
		return "", a.fail(nil, clitext.SkillErrNoName, nil)
	}
	agentName := strings.TrimSpace(input.Get(paramAgent))
	if (agentName != "") == input.Bool(skillParamDefault) {
		return "", a.fail(nil, clitext.SkillErrScope, nil)
	}
	off := input.Bool(skillParamOff)
	when := strings.TrimSpace(input.Get(skillParamWhen))
	if off && when != "" {
		return "", a.fail(nil, clitext.SkillErrWhenOff, nil)
	}
	if agentName != "" {
		if _, ok := agent.NewStore(DefaultAgentsRoot()).Get(agentName); !ok {
			return "", &UnknownError{Kind: kindAgent, Name: agentName}
		}
	}
	if err := a.checkLibrary(name); err != nil {
		return "", err
	}
	activation, err := state.NewSkillActivation(name, when)
	if err != nil {
		return "", a.fail(err, clitext.SkillErrCondition, clitext.Params{clitext.ParamWhen: when})
	}
	if agentName != "" {
		err = a.store.SetSkillAgentUse(agentName, activation, !off)
	} else {
		err = a.store.SetSkillDefaultUse(activation, !off)
	}
	if err != nil {
		return "", err
	}
	return a.reply(name, agentName, when, off), nil
}

func (a skillActivator) checkLibrary(name string) error {
	_, err := skilllibrary.Open(a.libraryRoot, nil).Get(name)
	if err == nil {
		return nil
	}
	if errors.Is(err, skilllibrary.ErrUnknownSkill) {
		return a.fail(err, clitext.SkillErrUnknown, clitext.Params{clitext.ParamName: name})
	}
	return a.fail(err, clitext.SkillErrLibrary, clitext.Params{clitext.ParamName: name})
}

func (a skillActivator) reply(name, agentName, when string, off bool) string {
	params := clitext.Params{clitext.ParamName: name}
	if agentName != "" {
		params[clitext.ParamAgent] = agentName
	}
	if when != "" {
		params[clitext.ParamWhen] = when
	}
	return a.cliMessages.For(a.lang()).Text(skillReplyKey(agentName != "", when != "", off), params)
}

func skillReplyKey(scoped, conditioned, off bool) clitext.Key {
	switch {
	case scoped && off:
		return clitext.SkillOffAgent
	case scoped && conditioned:
		return clitext.SkillOnAgentWhen
	case scoped:
		return clitext.SkillOnAgent
	case off:
		return clitext.SkillOffDefault
	case conditioned:
		return clitext.SkillOnDefaultWhen
	default:
		return clitext.SkillOnDefault
	}
}

func (a skillActivator) fail(cause error, key clitext.Key, params clitext.Params) error {
	return a.cliMessages.Failure(i18n.Resolve(a.lang()), cause, key, params)
}
