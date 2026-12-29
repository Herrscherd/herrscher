package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
)

var errUnknownMergeState = errors.New("unknown merge state")

func knownPullRequestState(state contracts.PullRequestState) bool {
	switch state {
	case contracts.PullRequestOpen, contracts.PullRequestClosed, contracts.PullRequestMerged:
		return true
	}
	return false
}

func knownMergeState(state forge.MergeState) bool {
	switch state {
	case forge.MergeStateUnknown, forge.MergeStateClean, forge.MergeStateConflicting,
		forge.MergeStateBlocked, forge.MergeStateBehind, forge.MergeStateDraft:
		return true
	}
	return false
}

func knownChecksState(state contracts.ChecksState) bool {
	switch state {
	case contracts.ChecksUnknown, contracts.ChecksNone, contracts.ChecksPending,
		contracts.ChecksPassed, contracts.ChecksFailed, contracts.ChecksActionRequired:
		return true
	}
	return false
}

func parseMergeState(text string) (forge.MergeState, error) {
	for state := forge.MergeStateUnknown; knownMergeState(state); state++ {
		if state.String() == text {
			return state, nil
		}
	}
	return forge.MergeStateUnknown, errUnknownMergeState
}

type enumText interface {
	~int
	String() string
}

func encodeEnum[Enum enumText](value Enum, parse func(string) (Enum, error)) ([]byte, error) {
	name := value.String()
	if _, err := parse(name); err != nil {
		return nil, fmt.Errorf("state: %s has no stored name: %w", name, err)
	}
	return []byte(name), nil
}

func decodeEnum[Enum enumText](data []byte, log *slog.Logger, parseText func(string) (Enum, error), known func(Enum) bool) Enum {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		value, parseErr := parseText(text)
		if parseErr != nil {
			return unrecognisedEnum[Enum](log, text)
		}
		return value
	}
	var number int
	if err := json.Unmarshal(data, &number); err == nil && known(Enum(number)) {
		return Enum(number)
	}
	return unrecognisedEnum[Enum](log, string(data))
}

func decodePersistedEnum[Enum enumText](raw json.RawMessage, current Enum, log *slog.Logger, parseText func(string) (Enum, error), known func(Enum) bool) Enum {
	if raw == nil {
		return current
	}
	return decodeEnum(raw, log, parseText, known)
}

func unrecognisedEnum[Enum enumText](log *slog.Logger, value string) Enum {
	log.Warn("state: pull request value not recognised, read as unknown", "value", value)
	var unknown Enum
	return unknown
}

type persistedPullRequestState contracts.PullRequestState

func (s persistedPullRequestState) MarshalText() ([]byte, error) {
	return encodeEnum(contracts.PullRequestState(s), contracts.ParsePullRequestState)
}

type persistedMergeState forge.MergeState

func (s persistedMergeState) MarshalText() ([]byte, error) {
	return encodeEnum(forge.MergeState(s), parseMergeState)
}

type persistedChecksState contracts.ChecksState

func (s persistedChecksState) MarshalText() ([]byte, error) {
	return encodeEnum(contracts.ChecksState(s), contracts.ParseChecksState)
}

// MarshalJSON stores the pull request enums as text.
func (s Session) MarshalJSON() ([]byte, error) {
	type plain Session
	return json.Marshal(struct {
		plain

		PullRequestState  persistedPullRequestState `json:"pullRequestState,omitempty"`
		PullRequestMerge  persistedMergeState       `json:"pullRequestMerge,omitempty"`
		PullRequestChecks persistedChecksState      `json:"pullRequestChecks,omitempty"`
	}{
		plain:             plain(s),
		PullRequestState:  persistedPullRequestState(s.PullRequestState),
		PullRequestMerge:  persistedMergeState(s.PullRequestMerge),
		PullRequestChecks: persistedChecksState(s.PullRequestChecks),
	})
}

func decodeSession(data []byte, log *slog.Logger, session *Session) error {
	type plain Session
	decoded := struct {
		*plain

		PullRequestState  json.RawMessage `json:"pullRequestState,omitempty"`
		PullRequestMerge  json.RawMessage `json:"pullRequestMerge,omitempty"`
		PullRequestChecks json.RawMessage `json:"pullRequestChecks,omitempty"`
	}{plain: (*plain)(session)}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	session.PullRequestState = decodePersistedEnum(decoded.PullRequestState, session.PullRequestState, log, contracts.ParsePullRequestState, knownPullRequestState)
	session.PullRequestMerge = decodePersistedEnum(decoded.PullRequestMerge, session.PullRequestMerge, log, parseMergeState, knownMergeState)
	session.PullRequestChecks = decodePersistedEnum(decoded.PullRequestChecks, session.PullRequestChecks, log, contracts.ParseChecksState, knownChecksState)
	return nil
}
