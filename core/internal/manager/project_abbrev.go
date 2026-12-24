package manager

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

const abbrevParam = "abbrev"

func (h *Handler) projectAbbrevSetRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	project, err := h.projectManaged(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	text, _ := input.Lookup(abbrevParam)
	abbrev, parseErr := projects.ParseAbbrev(text)
	if parseErr != nil {
		return contracts.Result{}, &InvalidValueError{Field: abbrevParam, Value: text, Hint: h.text(clitext.ProjectHintAbbrev, nil)}
	}
	reply := h.text(clitext.ProjectAbbrevSet, clitext.Params{clitext.ParamName: project.Name, clitext.ParamAbbrev: abbrev.String()})
	return h.commitAbbrev(ctx, input, project, abbrev, reply)
}

func (h *Handler) projectAbbrevClearRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	project, err := h.projectManaged(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	reply := h.text(clitext.ProjectAbbrevCleared, clitext.Params{clitext.ParamName: project.Name})
	return h.commitAbbrev(ctx, input, project, projects.Abbrev{}, reply)
}

func (h *Handler) commitAbbrev(ctx context.Context, input contracts.Input, project projects.Project, abbrev projects.Abbrev, reply string) (contracts.Result, error) {
	updated := project
	updated.Abbrev = abbrev
	return h.commitProjectChange(ctx, input, updated, func(by authz.Actor, now time.Time) error {
		return h.st.SetProjectAbbrev(project.Name, abbrev, by, now)
	}, reply)
}
