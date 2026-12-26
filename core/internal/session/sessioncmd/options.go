package sessioncmd

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

func (n LifecycleNeeds) onOption(err error) error {
	if unnamed, found := errors.AsType[*workplace.ProjectNameError](err); found {
		return n.invalid(paramProject, unnamed.Name, clitext.ProjectHintName, nil)
	}
	if alone, found := errors.AsType[*workplace.RepositoryAloneError](err); found {
		return n.invalid(paramRepo, alone.Repository, clitext.ProjectHintRepoProject, nil)
	}
	if unnamed, found := errors.AsType[*lifecycle.MemoryProjectError](err); found {
		return n.invalid(paramMemoryProject, unnamed.Name, clitext.ProjectHintName, nil)
	}
	if looped, found := errors.AsType[*lifecycle.AncestryError](err); found {
		return n.invalid(paramParent, looped.Parent, clitext.SessionHintParent, clitext.Params{clitext.ParamName: looped.Session})
	}
	if silent, found := errors.AsType[*lifecycle.NoChatError](err); found {
		return n.invalid(paramGateways, silent.Gateways, clitext.SessionHintGateways, nil)
	}
	return err
}

func (n LifecycleNeeds) invalid(option, value string, hint clitext.Key, params clitext.Params) error {
	return &cli.InvalidValueError{Field: option, Value: value, Hint: n.text(hint, params)}
}
