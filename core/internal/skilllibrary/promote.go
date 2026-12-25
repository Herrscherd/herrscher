package skilllibrary

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/skills"
)

// Sentinel errors of a promotion, matched with errors.Is.
var (
	ErrNotLearned      = errors.New("the memory entry is not a learned skill")
	ErrArchivedLearned = errors.New("the learned skill is archived")
	ErrEmptyLearned    = errors.New("the learned skill has no body")
	ErrInactiveLearned = errors.New("the learned skill is not active")
	ErrUnusableName    = errors.New("the name cannot be the folder of a skill")
)

// Promotion is a learned skill to copy into the library. An empty Name keeps the one it was learned under.
type Promotion struct {
	Key   string
	Node  contracts.Node
	Name  string
	Owner Owner
	Note  string
}

// Target returns the name the skill takes in the library.
func (p Promotion) Target() string {
	if p.Name != "" {
		return p.Name
	}
	return skills.LearnedName(p.Key)
}

func (p Promotion) check() error {
	switch {
	case p.Node.Kind != contracts.KindSkill:
		return ErrNotLearned
	case p.Node.Meta[contracts.MetaState] == contracts.StateArchived:
		return ErrArchivedLearned
	case strings.TrimSpace(p.Node.Body) == "":
		return ErrEmptyLearned
	case !skills.UsableName(p.Target()):
		return ErrUnusableName
	}
	return nil
}

// Promote copies a learned skill into the library, whose first version holds what the sessions were given.
func (d *Desk) Promote(ctx context.Context, actor authz.Actor, promotion Promotion) (Written, error) {
	if err := promotion.check(); err != nil {
		return Written{}, err
	}
	body, ok := skills.RenderLearned(promotion.Target(), promotion.Node)
	if !ok {
		return Written{}, ErrInactiveLearned
	}
	spec := Spec{Name: promotion.Target(), Owner: promotion.Owner, Source: SourceLearned}
	return d.Create(ctx, actor, spec, Body(body), promotion.Note)
}
