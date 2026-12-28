package connectors

import (
	"context"
	"errors"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const reasonRunes = 300

func withReason(entry Entry, err error, fallback Reason) Entry {
	pathErr, isPathFault := errors.AsType[*InvalidLocalPathError](err)
	switch {
	case errors.Is(err, ErrOperatorOnly):
		entry.Reason = ReasonOperatorOnly
	case errors.Is(err, ErrOperatorOnlyParam):
		entry.Reason = ReasonOperatorOnlyParam
	case errors.Is(err, ErrJournalFull):
		entry.Reason = ReasonJournalFull
	case errors.Is(err, contracts.ErrUnknownOperation):
		entry.Reason = ReasonUnknownOperation
	case errors.Is(err, ErrLocalSymlink):
		entry.Reason = ReasonLocalSymlink
	case errors.Is(err, ErrLocalShortName):
		entry.Reason = ReasonLocalShortName
	case errors.Is(err, ErrLocalPathProtected):
		entry.Reason = ReasonLocalPathProtected
	case errors.Is(err, ErrLocalPathOutside):
		entry.Reason = ReasonLocalPathOutside
	case isPathFault:
		entry.Reason = pathErr.Reason
	default:
		entry.Reason, entry.Cause = fallback, err.Error()
	}
	return entry
}

func (s Service) reserve(ctx context.Context, caller Caller, entry Entry) error {
	now := time.Now().UTC()
	err := s.checkRoom(ctx, caller, now)
	if err == nil {
		err = s.catalog.Journal().Reserve(ctx, caller.Incarnation, now)
	}
	if err != nil {
		entry.Outcome = OutcomeRefused
		s.record(ctx, caller, withReason(entry, err, ReasonRefused))
	}
	return err
}

// RecordAdd journals an instance a session connected, or asked the operator
// to connect, under the session's incarnation. The entry holds the instance
// and the outcome, never a setting. A failed add carries its error. An entry
// that cannot be written is returned as a JournalError.
func (s Service) RecordAdd(ctx context.Context, caller Caller, instance string, outcome Outcome, addErr error) error {
	if !caller.isOperator() && caller.Incarnation == "" {
		return ErrNoIncarnation
	}
	return s.finish(ctx, caller, Entry{Instance: instance, Op: OpAdd, Outcome: outcome}, addErr)
}

// Log reads the journal.
func (s Service) Log(filter Filter, limit int) (Log, error) {
	return s.catalog.Journal().Read(filter, limit)
}

func (s Service) finish(ctx context.Context, caller Caller, entry Entry, opErr error) error {
	if entry.Outcome == "" {
		entry.Outcome = OutcomeDone
	}
	if opErr != nil {
		if entry.Outcome == OutcomeDone {
			entry.Outcome = OutcomeFailed
		}
		fallback := ReasonFailed
		if entry.Outcome == OutcomeRefused {
			fallback = ReasonRefused
		}
		entry = withReason(entry, opErr, fallback)
		entry.Bytes = 0
	}
	if err := s.append(ctx, caller, entry); err != nil {
		slog.Warn("connector journal append failed", "family", s.catalog.family, "instance", entry.Instance, "path", entry.Path, "session", caller.Session, "op", string(entry.Op), "outcome", string(entry.Outcome), "err", err)
		if opErr != nil {
			return opErr
		}
		return &JournalError{Changes: entry.reachedTheServiceAsWrite(), Cause: err}
	}
	return opErr
}

func (s Service) record(ctx context.Context, caller Caller, entry Entry) {
	if err := s.append(ctx, caller, entry); err != nil {
		slog.Warn("connector journal append", "family", s.catalog.family, "instance", entry.Instance, "err", err)
	}
}

func (s Service) append(ctx context.Context, caller Caller, entry Entry) error {
	entry.Time = time.Now().UTC()
	entry.Session = caller.Session
	entry.Incarnation = caller.Incarnation
	entry.Agent = caller.Agent
	if runes := []rune(entry.Cause); len(runes) > reasonRunes {
		entry.Cause = string(runes[:reasonRunes])
	}
	journal := s.catalog.Journal()
	written, err := journal.appendSized(context.WithoutCancel(ctx), entry)
	if err != nil {
		return err
	}
	s.usage.add(fileKey(entry.Incarnation), written)
	if s.directory != nil {
		if err := journal.PruneWhenDue(context.WithoutCancel(ctx), entry.Time, s.liveIncarnations()); err != nil {
			slog.Warn("connector journal prune", "family", s.catalog.family, "err", err)
		}
	}
	return nil
}
