package connectors

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ErrRepositoryRefused reports a repository no connection gives the caller at the level asked for. It is the same for a repository no connection covers and one the caller may not reach, so the refusal reveals nothing about the connections.
var ErrRepositoryRefused = errors.New("no connection of this connector gives you this repository at this level")

// ErrRepositoryMalformed reports a repository name that is not one owner and one name, each made of letters, digits, dots, dashes and underscores.
var ErrRepositoryMalformed = errors.New("the repository is not an owner/name pair")

const opRepository Op = "repository"

var repositorySegment = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,99}$`)

// CanonicalRepository is the owner/name spelling the host compares repositories with: lowercase, exactly two segments, no dot-dot in either.
func CanonicalRepository(raw string) (string, error) {
	owner, name, found := strings.Cut(strings.ToLower(raw), "/")
	if !found || !validRepositorySegment(owner) || !validRepositorySegment(name) {
		return "", ErrRepositoryMalformed
	}
	return owner + "/" + name, nil
}

func validRepositorySegment(segment string) bool {
	return repositorySegment.MatchString(segment) && !strings.Contains(segment, "..")
}

// AdmitRepository returns the connection that lets caller run effect on repository. The repository is canonicalised first; a connection covers it only through a folder spelled the same way once canonicalised, and a folder that does not canonicalise covers nothing. The operator is admitted on any covering connection; a session needs the level its agent holds on it. A refusal is journalled, with the repository as the caller spelled it.
func (s Service) AdmitRepository(ctx context.Context, caller Caller, repository string, effect contracts.Effect) (Instance, error) {
	if !caller.isOperator() && caller.Incarnation == "" {
		return Instance{}, ErrNoIncarnation
	}
	instance, err := s.admitRepository(caller, repository, effect)
	if err != nil {
		s.record(ctx, caller, withPaths(Entry{Op: opRepository, Outcome: OutcomeRefused, Reason: err.Error()}, []string{repository}))
	}
	return instance, err
}

func (s Service) admitRepository(caller Caller, repository string, effect contracts.Effect) (Instance, error) {
	if !caller.isOperator() && effect == contracts.EffectAdmin {
		return Instance{}, ErrOperatorOnly
	}
	canonical, err := CanonicalRepository(repository)
	if err != nil {
		return Instance{}, err
	}
	access, grantable := need(effect)
	if !caller.isOperator() && !grantable {
		return Instance{}, ErrUnknownEffect
	}
	instances, err := s.catalog.Load()
	if err != nil {
		return Instance{}, err
	}
	slices.SortFunc(instances, func(a, b Instance) int { return strings.Compare(a.Name, b.Name) })
	for _, instance := range instances {
		if !covers(instance, canonical) {
			continue
		}
		if caller.isOperator() || instance.AccessOf(caller.Agent).Allows(access) {
			return instance, nil
		}
	}
	return Instance{}, ErrRepositoryRefused
}

func covers(instance Instance, canonical string) bool {
	return slices.ContainsFunc(instance.Folders, func(folder string) bool {
		spelled, err := CanonicalRepository(folder)
		return err == nil && spelled == canonical
	})
}
