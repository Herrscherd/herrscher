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

// TrackedGate carries the operator's answer about tracked provider files into a provisioning. Pause runs a wait with the MCP slot given back, and reports whether the operation holds the slot again afterwards.
type TrackedGate struct {
	Consent   TrackedConsent
	Questions *TrackedQuestions
	Pause     func(ctx context.Context, wait func()) bool
}

// WithTrackedConsent carries the operator's answer about tracked provider files into a provisioning.
func WithTrackedConsent(ctx context.Context, gate TrackedGate) context.Context {
	return context.WithValue(ctx, trackedConsentKey{}, gate)
}

func trackedGateFrom(ctx context.Context) (TrackedGate, bool) {
	gate, ok := ctx.Value(trackedConsentKey{}).(TrackedGate)
	return gate, ok
}

func (g TrackedGate) yield(ctx context.Context, wait func()) bool {
	if g.Pause == nil {
		wait()
		return true
	}
	return g.Pause(ctx, wait)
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
	accepted, regenerated, err := leaveUnregeneratedTracked(worktree, tracked, files)
	if err != nil {
		return nil, err
	}
	if len(regenerated) == 0 {
		return accepted, nil
	}
	gate, ok := trackedGateFrom(ctx)
	if !ok {
		return nil, &TrackedFileError{Path: regenerated[0].name}
	}
	if carriesEnvironment(selection) {
		return nil, &TrackedSecretError{Path: regenerated[0].name}
	}
	return acceptRegeneratedTracked(ctx, worktree, gate, regenerated, files, accepted)
}

func leaveUnregeneratedTracked(worktree string, tracked []trackedFile, files []providerFile) (map[string]string, []trackedFile, error) {
	accepted := make(map[string]string, len(tracked))
	var regenerated []trackedFile
	for _, file := range tracked {
		if slices.ContainsFunc(files, func(generated providerFile) bool { return generated.rel == file.rel }) {
			regenerated = append(regenerated, file)
			continue
		}
		hash, err := currentTrackedHash(worktree, file.rel)
		if err != nil {
			return nil, nil, err
		}
		accepted[file.rel] = hash
	}
	return accepted, regenerated, nil
}

func acceptRegeneratedTracked(ctx context.Context, worktree string, gate TrackedGate, regenerated []trackedFile, files []providerFile, accepted map[string]string) (map[string]string, error) {
	retained, err := retainedTrackedFiles(worktree, regenerated, files)
	if err != nil {
		return nil, err
	}
	for _, file := range regenerated {
		wanted := footprintOf(providerContent(files, file.rel))
		if hash, kept := retained[file.rel]; kept && gate.Consent(ctx, file.name, false) {
			accepted[file.rel] = hash
			continue
		}
		hash, err := askTrackedConsent(ctx, worktree, gate, file, wanted)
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
	outcomeUnsettled trackedOutcome = iota + 1
	outcomeRefused
	outcomeAccepted
)

type trackedQuestion struct {
	done    chan struct{}
	asked   string
	wanted  string
	outcome trackedOutcome
}

// TrackedQuestions shares one question per provider file and worktree among the provisionings of a process.
type TrackedQuestions struct {
	mu   sync.Mutex
	open map[trackedQuestionKey]*trackedQuestion
}

func (q *TrackedQuestions) begin(key trackedQuestionKey, asked, wanted string) (*trackedQuestion, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if pending, ok := q.open[key]; ok {
		return pending, false
	}
	if q.open == nil {
		q.open = make(map[trackedQuestionKey]*trackedQuestion)
	}
	pending := &trackedQuestion{done: make(chan struct{}), asked: asked, wanted: wanted, outcome: outcomeUnsettled}
	q.open[key] = pending
	return pending, true
}

func (q *TrackedQuestions) finish(key trackedQuestionKey, pending *trackedQuestion, outcome trackedOutcome) {
	q.mu.Lock()
	delete(q.open, key)
	q.mu.Unlock()
	pending.outcome = outcome
	close(pending.done)
}

func askTrackedConsent(ctx context.Context, worktree string, gate TrackedGate, file trackedFile, wanted string) (string, error) {
	key := trackedQuestionKey{worktree: worktree, name: file.name}
	for range maxTrackedQuestions {
		asked, err := currentTrackedHash(worktree, file.rel)
		if err != nil {
			return "", err
		}
		hash, settled, err := askTrackedConsentOnce(ctx, gate, file, key, asked, wanted)
		if err != nil {
			return "", err
		}
		if settled {
			return hash, nil
		}
	}
	return "", &TrackedFileError{Path: file.name}
}

func askTrackedConsentOnce(ctx context.Context, gate TrackedGate, file trackedFile, key trackedQuestionKey, asked, wanted string) (string, bool, error) {
	pending, first := gate.Questions.begin(key, asked, wanted)
	if first {
		return answerTrackedQuestion(ctx, gate, file, key, pending)
	}
	return waitTrackedQuestion(ctx, gate, pending, file.name, asked, wanted)
}

func waitTrackedQuestion(ctx context.Context, gate TrackedGate, pending *trackedQuestion, name, asked, wanted string) (string, bool, error) {
	settled := false
	if !gate.yield(ctx, func() { settled = awaitTrackedQuestion(ctx, pending) }) || !settled {
		return "", false, &TrackedFileError{Path: name}
	}
	switch {
	case pending.outcome == outcomeRefused:
		return "", false, &TrackedFileError{Path: name}
	case pending.outcome == outcomeAccepted && pending.asked == asked && pending.wanted == wanted:
		return asked, true, nil
	default:
		return "", false, nil
	}
}

func awaitTrackedQuestion(ctx context.Context, pending *trackedQuestion) bool {
	select {
	case <-pending.done:
		return true
	case <-ctx.Done():
		return false
	}
}

func answerTrackedQuestion(ctx context.Context, gate TrackedGate, file trackedFile, key trackedQuestionKey, pending *trackedQuestion) (string, bool, error) {
	outcome := outcomeUnsettled
	defer func() { gate.Questions.finish(key, pending, outcome) }()
	said := false
	if !gate.yield(ctx, func() { said = gate.Consent(ctx, file.name, true) }) {
		return "", false, &TrackedFileError{Path: file.name}
	}
	if !said {
		if ctx.Err() == nil {
			outcome = outcomeRefused
		}
		return "", false, &TrackedFileError{Path: file.name}
	}
	answered, err := currentTrackedHash(key.worktree, file.rel)
	if err != nil {
		return "", false, err
	}
	if answered != pending.asked {
		return "", false, nil
	}
	outcome = outcomeAccepted
	return pending.asked, true, nil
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
		return len(server.Env) > 0 || len(server.Headers) > 0
	})
}
