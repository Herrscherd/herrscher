package skilllibrary

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// UnknownAgentError reports an activation for an agent that does not exist.
type UnknownAgentError struct {
	Name string
}

func (e *UnknownAgentError) Error() string {
	return fmt.Sprintf("unknown agent %q", e.Name)
}

// Notice names the missing agent in the language of the caller.
func (e *UnknownAgentError) Notice() contracts.Notice {
	return clitext.NamedNotice(contracts.CodeUnknownAgent, e.Name)
}

// Uses keeps the skills each agent loads, and those of an agent that chose none.
type Uses interface {
	SkillAgentUseHas(agent, name string) bool
	SkillDefaultUseHas(name string) bool
	SetSkillAgentUse(agent string, activation Activation, use bool) (bool, error)
	SetSkillDefaultUse(activation Activation, use bool) error
	SkillUsesOf(name string) []SkillUse
}

// Agents says which agents exist, and which of them the actor may see.
type Agents interface {
	Has(name string) bool
	Visible(actor authz.Actor, name string) bool
}

// UseChange switches a skill on or off for an agent, or for every agent that chose no skill when Agent is empty.
type UseChange struct {
	Name  string
	Agent string
	When  string
	Off   bool
}

// Used is a change of use as it was kept. Emptied says that the agent has no skill of its own any more.
type Used struct {
	Activation Activation
	Emptied    bool
}

// UnsavedUseError reports a change of use the storage refused.
type UnsavedUseError struct {
	Err error
}

func (e *UnsavedUseError) Error() string {
	return fmt.Sprintf("the use of the skill was not kept: %v", e.Err)
}

func (e *UnsavedUseError) Unwrap() error {
	return e.Err
}

// Use applies change. A skill the actor cannot read can still be switched off where it is in use.
func (d *Desk) Use(actor authz.Actor, change UseChange) (Used, error) {
	if change.Agent != "" && !d.needs.Agents.Has(change.Agent) {
		return Used{}, &UnknownAgentError{Name: change.Agent}
	}
	if !change.Off || !d.inUse(change) {
		if _, err := d.Skill(actor, change.Name); err != nil {
			return Used{}, err
		}
	}
	activation, err := NewActivation(change.Name, change.When)
	if err != nil {
		return Used{}, err
	}
	emptied, err := d.keep(change, activation)
	if err != nil {
		return Used{}, &UnsavedUseError{Err: err}
	}
	return Used{Activation: activation, Emptied: emptied}, nil
}

func (d *Desk) inUse(change UseChange) bool {
	if change.Agent == "" {
		return d.needs.Uses.SkillDefaultUseHas(change.Name)
	}
	return d.needs.Uses.SkillAgentUseHas(change.Agent, change.Name)
}

func (d *Desk) keep(change UseChange, activation Activation) (bool, error) {
	if change.Agent == "" {
		return false, d.needs.Uses.SetSkillDefaultUse(activation, !change.Off)
	}
	return d.needs.Uses.SetSkillAgentUse(change.Agent, activation, !change.Off)
}
