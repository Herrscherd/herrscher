package agent

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sync"
)

const maxTrackedQuestions = 3

// TrackedConsent answers whether the operator accepts that git tracks the provider file rel and that it is regenerated; without ask it answers only whether the regeneration needs no question.
type TrackedConsent func(ctx context.Context, rel string, ask bool) bool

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

type trackedFile struct {
	name string
	rel  string
}

func admitTrackedFiles(ctx context.Context, worktree string, selection MCPSelection, files []providerFile) (map[string]string, error) {
	tracked, err := trackedProviderFiles(ctx, worktree)
	if err != nil {
		return nil, err
	}
	if len(tracked) == 0 {
		return make(map[string]string), nil
	}
	consent := trackedConsentFrom(ctx)
	if consent == nil {
		return nil, &TrackedFileError{Path: tracked[0].name}
	}
	if carriesEnvironment(selection) {
		return nil, &TrackedSecretError{Path: tracked[0].name}
	}
	retained, err := retainedTrackedFiles(worktree, tracked, files)
	if err != nil {
		return nil, err
	}
	accepted := make(map[string]string, len(tracked))
	for _, file := range tracked {
		if hash, kept := retained[file.rel]; kept && consent(ctx, file.name, false) {
			accepted[file.rel] = hash
			continue
		}
		hash, err := askTrackedConsent(ctx, worktree, consent, file)
		if err != nil {
			return nil, err
		}
		accepted[file.rel] = hash
	}
	return accepted, nil
}

func retainedTrackedFiles(worktree string, tracked []trackedFile, files []providerFile) (map[string]string, error) {
	retained := make(map[string]string, len(tracked))
	err := withHome(worktree, func(home homeFS) error {
		recorded, err := readFootprints(home)
		if err != nil {
			return err
		}
		for _, file := range tracked {
			current, err := currentHash(home, file.rel)
			if err != nil {
				return err
			}
			validated, known := recorded.Validated[file.rel]
			if known && current == validated && current == footprintOf(providerContent(files, file.rel)) {
				retained[file.rel] = current
			}
		}
		return nil
	})
	return retained, err
}

func providerContent(files []providerFile, rel string) []byte {
	idx := slices.IndexFunc(files, func(file providerFile) bool { return file.rel == rel })
	if idx < 0 {
		return nil
	}
	return files[idx].content
}

type trackedQuestionKey struct {
	worktree string
	name     string
}

type trackedOutcome int

const (
	outcomeRefused trackedOutcome = iota + 1
	outcomeChanged
	outcomeAccepted
)

type trackedQuestion struct {
	done    chan struct{}
	asked   string
	outcome trackedOutcome
}

type questionBook struct {
	mu   sync.Mutex
	open map[trackedQuestionKey]*trackedQuestion
}

var trackedQuestions = &questionBook{open: make(map[trackedQuestionKey]*trackedQuestion)}

func (b *questionBook) begin(key trackedQuestionKey) (*trackedQuestion, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if pending, ok := b.open[key]; ok {
		return pending, false
	}
	pending := &trackedQuestion{done: make(chan struct{})}
	b.open[key] = pending
	return pending, true
}

func (b *questionBook) finish(key trackedQuestionKey, pending *trackedQuestion, asked string, outcome trackedOutcome) {
	b.mu.Lock()
	delete(b.open, key)
	b.mu.Unlock()
	pending.asked = asked
	pending.outcome = outcome
	close(pending.done)
}

func askTrackedConsent(ctx context.Context, worktree string, consent TrackedConsent, file trackedFile) (string, error) {
	key := trackedQuestionKey{worktree: worktree, name: file.name}
	for range maxTrackedQuestions {
		asked, err := currentTrackedHash(worktree, file.rel)
		if err != nil {
			return "", err
		}
		pending, first := trackedQuestions.begin(key)
		if first {
			answered, said, err := answerTrackedQuestion(ctx, worktree, consent, file, asked, key, pending)
			if err != nil {
				return "", err
			}
			if !said {
				return "", &TrackedFileError{Path: file.name}
			}
			if answered == asked {
				return asked, nil
			}
			continue
		}
		select {
		case <-pending.done:
		case <-ctx.Done():
			return "", &TrackedFileError{Path: file.name}
		}
		if pending.outcome == outcomeRefused {
			return "", &TrackedFileError{Path: file.name}
		}
		if pending.outcome == outcomeAccepted && pending.asked == asked {
			return asked, nil
		}
	}
	return "", &TrackedFileError{Path: file.name}
}

func answerTrackedQuestion(ctx context.Context, worktree string, consent TrackedConsent, file trackedFile, asked string, key trackedQuestionKey, pending *trackedQuestion) (string, bool, error) {
	outcome := outcomeRefused
	defer func() { trackedQuestions.finish(key, pending, asked, outcome) }()
	if !consent(ctx, file.name, true) {
		return "", false, nil
	}
	answered, err := currentTrackedHash(worktree, file.rel)
	if err != nil {
		return "", true, err
	}
	outcome = outcomeChanged
	if answered == asked {
		outcome = outcomeAccepted
	}
	return answered, true, nil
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
