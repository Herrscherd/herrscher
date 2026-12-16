package manager

import (
	"context"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	kindInput = "kind"
	refInput  = "ref"
)

func (h *Handler) projectElementRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	project, err := h.projectManaged(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	kind, err := h.projectElementKindInput(input)
	if err != nil {
		return contracts.Result{}, err
	}
	ref, err := h.requiredInput(input, refInput, clitext.ProjectHintElementRef)
	if err != nil {
		return contracts.Result{}, err
	}
	if kind == state.ElementRepo && !slices.Contains(project.Repos, ref) {
		return contracts.Result{}, &RepoNotInProjectError{Repo: ref, Project: project.Name}
	}
	visibility, err := h.projectElementVisibilityInput(input)
	if err != nil {
		return contracts.Result{}, err
	}
	actor, err := h.actorOfCaller(ctx)
	if err != nil {
		return contracts.Result{}, h.projectFault(project.Name, err)
	}
	var token string
	saved := h.persisted(func() error {
		issued, setErr := h.st.SetProjectElementVisibility(project.Name, kind, ref, visibility, actor, time.Now())
		token = issued
		return setErr
	})
	if saved != nil {
		return contracts.Result{}, h.projectFault(project.Name, saved)
	}
	text := h.text(clitext.ProjectElementSet, clitext.Params{clitext.ParamName: project.Name, clitext.ParamKind: string(kind), clitext.ParamRef: ref, clitext.ParamVisibility: string(visibility)})
	if visibility == state.VisibilityPublic {
		text += "\n" + h.text(clitext.ProjectElementLink, clitext.Params{clitext.ParamToken: token})
	}
	return h.projectElementReply(input, project, projectElementView{Kind: string(kind), Ref: ref, Visibility: string(visibility), Token: token}, text)
}

type projectElementView struct {
	Name       string   `json:"name"`
	Repos      []string `json:"repos"`
	Kind       string   `json:"kind"`
	Ref        string   `json:"ref"`
	Visibility string   `json:"visibility"`
	Token      string   `json:"token,omitempty"`
}

func (h *Handler) projectElementReply(input contracts.Input, project state.Project, element projectElementView, text string) (contracts.Result, error) {
	if !input.JSON {
		return contracts.DataResult(text), nil
	}
	element.Name = project.Name
	element.Repos = project.Repos
	if element.Repos == nil {
		element.Repos = []string{}
	}
	return jsonResult(element)
}

func (h *Handler) projectElementKindInput(input contracts.Input) (state.ElementKind, error) {
	text, _ := input.Lookup(kindInput)
	kind, err := state.ParseElementKind(text)
	if err != nil {
		return "", &InvalidValueError{Field: kindInput, Value: text, Hint: h.text(clitext.ProjectHintElementKind, allowedParams(state.ElementKinds()))}
	}
	return kind, nil
}

func (h *Handler) projectElementVisibilityInput(input contracts.Input) (state.Visibility, error) {
	text, _ := input.Lookup(visibilityInput)
	visibility, err := state.ParseVisibility(text)
	if err != nil {
		return "", &InvalidValueError{Field: visibilityInput, Value: text, Hint: h.text(clitext.ProjectHintVisibility, allowedParams(state.Visibilities()))}
	}
	return visibility, nil
}

func (h *Handler) projectAsSeenBy(ctx context.Context, project state.Project) state.Project {
	viewer := h.viewerOf(ctx)
	seen := state.Project{ID: project.ID, Name: project.Name, Abbrev: project.Abbrev, Visibility: project.Visibility}
	seen.Repos = slices.DeleteFunc(slices.Clone(project.Repos), func(repo string) bool {
		return !h.st.ElementVisibleTo(project.Name, state.ElementRepo, repo, viewer, "")
	})
	return seen
}
