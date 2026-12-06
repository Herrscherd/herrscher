package agent

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
)

const maxTrackedQuestions = 3

// TrackedConsent answers whether the operator accepts that git tracks the provider file rel and that it is regenerated.
type TrackedConsent func(ctx context.Context, rel string) bool

type trackedConsentKey struct{}

// WithTrackedConsent carries the operator's answer about tracked provider files into a provisioning.
func WithTrackedConsent(ctx context.Context, consent TrackedConsent) context.Context {
	return context.WithValue(ctx, trackedConsentKey{}, consent)
}

func trackedConsentFrom(ctx context.Context) TrackedConsent {
	consent, ok := ctx.Value(trackedConsentKey{}).(TrackedConsent)
	if !ok {
		return nil
	}
	return consent
}

// TrackedSecretError reports a provider file git tracks that would receive the environment values of its MCP servers.
type TrackedSecretError struct {
	Path string
}

func (e *TrackedSecretError) Error() string {
	return e.Path + " is tracked by git and its MCP servers carry environment values, refusing to write them into it"
}

func admitTrackedFiles(ctx context.Context, worktree string, selection MCPSelection) (map[string]string, error) {
	tracked, err := trackedProviderFiles(ctx, worktree)
	if err != nil {
		return nil, err
	}
	if len(tracked) == 0 {
		return make(map[string]string), nil
	}
	consent := trackedConsentFrom(ctx)
	if consent == nil {
		return nil, &TrackedFileError{Path: tracked[0]}
	}
	if carriesEnvironment(selection) {
		return nil, &TrackedSecretError{Path: tracked[0]}
	}
	generated, err := generatedTrackedFiles(worktree, tracked)
	if err != nil {
		return nil, err
	}
	accepted := make(map[string]string, len(tracked))
	for _, rel := range tracked {
		if hash, known := generated[rel]; known {
			accepted[rel] = hash
			continue
		}
		hash, err := askTrackedConsent(ctx, worktree, consent, rel)
		if err != nil {
			return nil, err
		}
		accepted[rel] = hash
	}
	return accepted, nil
}

func askTrackedConsent(ctx context.Context, worktree string, consent TrackedConsent, rel string) (string, error) {
	for range maxTrackedQuestions {
		asked, err := currentTrackedHash(worktree, rel)
		if err != nil {
			return "", err
		}
		if !consent(ctx, rel) {
			return "", &TrackedFileError{Path: rel}
		}
		answered, err := currentTrackedHash(worktree, rel)
		if err != nil {
			return "", err
		}
		if answered == asked {
			return asked, nil
		}
	}
	return "", &TrackedFileError{Path: rel}
}

func generatedTrackedFiles(worktree string, rels []string) (map[string]string, error) {
	generated := make(map[string]string, len(rels))
	err := withHome(worktree, func(home homeFS) error {
		recorded, err := readFootprints(home)
		if err != nil {
			return err
		}
		for _, rel := range rels {
			hash, err := currentHash(home, rel)
			if err != nil {
				return err
			}
			if hash != "" && recorded.Validated[rel] == hash {
				generated[rel] = hash
			}
		}
		return nil
	})
	return generated, err
}

func currentTrackedHash(worktree, rel string) (string, error) {
	var hash string
	err := withHome(worktree, func(home homeFS) error {
		var err error
		hash, err = currentHash(home, rel)
		return err
	})
	return hash, err
}

func currentHash(home homeFS, rel string) (string, error) {
	content, err := home.read(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", rel, err)
	}
	return footprintOf(content), nil
}

func carriesEnvironment(selection MCPSelection) bool {
	return slices.ContainsFunc(selection.Servers, func(server MCPServer) bool {
		return len(server.Env) > 0
	})
}
