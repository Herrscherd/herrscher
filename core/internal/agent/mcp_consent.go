package agent

import (
	"context"
	"slices"
)

// TrackedConsent answers whether the operator accepts that git tracks the provider file rel and that it is regenerated.
type TrackedConsent func(ctx context.Context, rel string) bool

type trackedConsentKey struct{}

// WithTrackedConsent carries the operator's answer about tracked provider files into a provisioning.
func WithTrackedConsent(ctx context.Context, consent TrackedConsent) context.Context {
	return context.WithValue(ctx, trackedConsentKey{}, consent)
}

func trackedConsentFrom(ctx context.Context) TrackedConsent {
	consent, _ := ctx.Value(trackedConsentKey{}).(TrackedConsent)
	return consent
}

// TrackedSecretError reports a provider file git tracks that would receive the environment values of its MCP servers.
type TrackedSecretError struct {
	Path string
}

func (e *TrackedSecretError) Error() string {
	return e.Path + " is tracked by git and its MCP servers carry environment values, refusing to write them into it"
}

func admitTrackedFiles(ctx context.Context, worktree string, selection MCPSelection) ([]string, error) {
	tracked, err := trackedProviderFiles(ctx, worktree)
	if err != nil {
		return nil, err
	}
	if len(tracked) == 0 {
		return nil, nil
	}
	consent := trackedConsentFrom(ctx)
	if consent == nil {
		return nil, &TrackedFileError{Path: tracked[0]}
	}
	if carriesEnvironment(selection) {
		return nil, &TrackedSecretError{Path: tracked[0]}
	}
	for _, rel := range tracked {
		if !consent(ctx, rel) {
			return nil, &TrackedFileError{Path: rel}
		}
	}
	return tracked, nil
}

func carriesEnvironment(selection MCPSelection) bool {
	return slices.ContainsFunc(selection.Servers, func(server MCPServer) bool {
		return len(server.Env) > 0
	})
}

func withoutAccepted(rels, accepted []string) []string {
	return slices.DeleteFunc(slices.Clone(rels), func(rel string) bool {
		return slices.Contains(accepted, rel)
	})
}
