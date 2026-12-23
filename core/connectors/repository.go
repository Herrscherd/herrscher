package connectors

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrRepositoryRefused reports a repository no connection gives the caller at the level asked for.
var ErrRepositoryRefused = localized.NewSentinel(clitext.HostFaultConnectorRepositoryRefused, "no connection of this connector gives you this repository at this level")

// ErrUnknownPrincipal reports a caller that is neither a session nor the operator, so no connection reaches it.
var ErrUnknownPrincipal = localized.NewSentinel(clitext.HostFaultUnknownPrincipal, "your identity is not recognised, so no connection of this connector reaches you")

// ErrRepositoryMalformed reports a repository name that is not one owner and one name, each made of letters, digits, dots, dashes and underscores.
var ErrRepositoryMalformed = localized.NewSentinel(clitext.HostFaultConnectorRepositoryMalformed, "the repository is not an owner/name pair")

const opRepository Op = "repository"

var repositorySegment = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,99}$`)

// CanonicalRepository returns the lowercase owner/name spelling of an ASCII repository.
func CanonicalRepository(raw string) (string, error) {
	if strings.IndexFunc(raw, func(r rune) bool { return r > unicode.MaxASCII }) >= 0 {
		return "", ErrRepositoryMalformed
	}
	owner, name, found := strings.Cut(strings.ToLower(raw), "/")
	if !found || !validRepositorySegment(owner) || !validRepositorySegment(name) {
		return "", ErrRepositoryMalformed
	}
	return owner + "/" + name, nil
}

func validRepositorySegment(segment string) bool {
	return repositorySegment.MatchString(segment) && !strings.Contains(segment, "..")
}

// AdmitRepository returns the connection letting caller run effect on repository, or a refusal.
func (s Service) AdmitRepository(ctx context.Context, caller Caller, repository string, effect contracts.Effect) (Instance, error) {
	return s.admitRepositoryWhere(ctx, caller, repository, effect, anyInstance)
}

func anyInstance(Instance) bool {
	return true
}

func (s Service) admitRepositoryWhere(ctx context.Context, caller Caller, repository string, effect contracts.Effect, accept func(Instance) bool) (Instance, error) {
	if !caller.isOperator() && caller.Incarnation == "" {
		if caller.Session == "" {
			return Instance{}, ErrUnknownPrincipal
		}
		return Instance{}, ErrNoIncarnation
	}
	instance, err := s.admitRepository(caller, repository, effect, accept)
	if err != nil {
		s.record(ctx, caller, withPaths(withReason(Entry{Op: opRepository, Outcome: OutcomeRefused}, err, ReasonRefused), []string{repository}))
	}
	return instance, err
}

func (s Service) admitRepository(caller Caller, repository string, effect contracts.Effect, accept func(Instance) bool) (Instance, error) {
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
		if !covers(instance, canonical) || !accept(instance) {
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
