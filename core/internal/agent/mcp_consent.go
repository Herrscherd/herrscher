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

type trackedGate struct {
	consent   TrackedConsent
	questions *TrackedQuestions
}

// WithTrackedConsent carries the operator's answer about tracked provider files into a provisioning.
func WithTrackedConsent(ctx context.Context, questions *TrackedQuestions, consent TrackedConsent) context.Context {
	return context.WithValue(ctx, trackedConsentKey{}, trackedGate{consent: consent, questions: questions})
}

func trackedGateFrom(ctx context.Context) (trackedGate, bool) {
	gate, ok := ctx.Value(trackedConsentKey{}).(trackedGate)
	return gate, ok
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
	gate, ok := trackedGateFrom(ctx)
	if !ok {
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
		if hash, kept := retained[file.rel]; kept && gate.consent(ctx, file.name, false) {
			accepted[file.rel] = hash
			continue
		}
		hash, err := askTrackedConsent(ctx, worktree, gate, file)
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

// TrackedQuestions shares one question per provider file and worktree among the provisionings of a process.
type TrackedQuestions struct {
	mu   sync.Mutex
	open map[trackedQuestionKey]*trackedQuestion
}

func (q *TrackedQuestions) begin(key trackedQuestionKey) (*trackedQuestion, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if pending, ok := q.open[key]; ok {
		return pending, false
	}
	if q.open == nil {
		q.open = make(map[trackedQuestionKey]*trackedQuestion)
	}
	pending := &trackedQuestion{done: make(chan struct{})}
	q.open[key] = pending
	return pending, true
}

func (q *TrackedQuestions) finish(key trackedQuestionKey, pending *trackedQuestion, asked string, outcome trackedOutcome) {
	q.mu.Lock()
	delete(q.open, key)
	q.mu.Unlock()
	pending.asked = asked
	pending.outcome = outcome
	close(pending.done)
}

func askTrackedConsent(ctx context.Context, worktree string, gate trackedGate, file trackedFile) (string, error) {
	key := trackedQuestionKey{worktree: worktree, name: file.name}
	for range maxTrackedQuestions {
		asked, err := currentTrackedHash(worktree, file.rel)
		if err != nil {
			return "", err
		}
		hash, settled, err := askTrackedConsentOnce(ctx, worktree, gate, file, key, asked)
		if err != nil {
			return "", err
		}
		if settled {
			return hash, nil
		}
	}
	return "", &TrackedFileError{Path: file.name}
}

func askTrackedConsentOnce(ctx context.Context, worktree string, gate trackedGate, file trackedFile, key trackedQuestionKey, asked string) (string, bool, error) {
	pending, first := gate.questions.begin(key)
	if first {
		return answerTrackedQuestion(ctx, worktree, gate, file, asked, key, pending)
	}
	return waitTrackedQuestion(ctx, pending, file.name, asked)
}

func waitTrackedQuestion(ctx context.Context, pending *trackedQuestion, name, asked string) (string, bool, error) {
	select {
	case <-pending.done:
	case <-ctx.Done():
		return "", false, &TrackedFileError{Path: name}
	}
	if pending.outcome == outcomeRefused {
		return "", false, &TrackedFileError{Path: name}
	}
	if pending.outcome == outcomeAccepted && pending.asked == asked {
		return asked, true, nil
	}
	return "", false, nil
}

func answerTrackedQuestion(ctx context.Context, worktree string, gate trackedGate, file trackedFile, asked string, key trackedQuestionKey, pending *trackedQuestion) (string, bool, error) {
	outcome := outcomeRefused
	defer func() { gate.questions.finish(key, pending, asked, outcome) }()
	if !gate.consent(ctx, file.name, true) {
		return "", false, &TrackedFileError{Path: file.name}
	}
	answered, err := currentTrackedHash(worktree, file.rel)
	if err != nil {
		return "", false, err
	}
	if answered != asked {
		outcome = outcomeChanged
		return "", false, nil
	}
	outcome = outcomeAccepted
	return asked, true, nil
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
