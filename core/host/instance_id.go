package host

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/instanceid"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type instanceOrigin int

const (
	instanceStored instanceOrigin = iota
	instanceConfigured
	instanceGenerated
)

func chooseInstanceID(messages *clitext.Messages, hostState *state.State, ids idRequest) (string, instanceOrigin, error) {
	stored := hostState.InstanceID
	if stored != "" && !instanceid.Validate(stored) {
		return "", instanceStored, &storedInstanceInvalidError{path: hostState.Path(), value: stored}
	}
	resolved, err := instanceid.Resolve(ids.instance.Value, ids.owner.Value)
	switch {
	case errors.Is(err, instanceid.ErrUnconfigured):
		if stored != "" {
			return stored, instanceStored, nil
		}
		return instanceid.Generate(), instanceGenerated, nil
	case err != nil:
		return "", instanceStored, requestedIDError(messages, ids, err)
	case stored == "":
		return resolved, instanceConfigured, nil
	case stored != resolved:
		return "", instanceStored, &instanceIDMismatchError{messages: messages, Have: stored, Want: resolved, Sessions: len(hostState.SnapshotSessions()), sourceKey: ids.requestKey(), remedyKey: ids.remedyKey()}
	}
	return stored, instanceStored, nil
}

func serveInstanceID(ctx context.Context, messages *clitext.Messages, announcer stateAnnouncer, hostState *state.State, options Options) (string, func(), error) {
	instID, origin, err := chooseInstanceID(messages, hostState, options.idRequest())
	if err != nil {
		return "", nil, err
	}
	release, err := claimInstance(ctx, messages, options.Runtime, instID)
	if err != nil {
		return "", nil, err
	}
	if persistErr := persistInstanceID(messages, announcer, hostState, instID, origin); persistErr != nil {
		release()
		return "", nil, persistErr
	}
	return instID, release, nil
}

func operatorInstanceID(messages *clitext.Messages, announcer stateAnnouncer, hostState *state.State, options Options) (string, error) {
	instID, origin, err := chooseInstanceID(messages, hostState, options.idRequest())
	if err != nil {
		return "", err
	}
	if options.OwnsState {
		return instID, persistInstanceID(messages, announcer, hostState, instID, origin)
	}
	switch origin {
	case instanceGenerated:
		return "", &instanceUnsetError{path: hostState.Path()}
	case instanceConfigured:
		hostState.AdoptInstanceID(instID)
	case instanceStored:
	}
	return instID, nil
}

func persistInstanceID(messages *clitext.Messages, announcer stateAnnouncer, hostState *state.State, instID string, origin instanceOrigin) error {
	if origin == instanceStored {
		return nil
	}
	if err := hostState.SetInstanceID(instID); err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.ServeInstancePersist, nil)
	}
	if origin == instanceGenerated {
		announcer.announce(clitext.InstanceGenerated, clitext.Params{clitext.ParamValue: instID})
	}
	return nil
}
