package delivery

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func heldLossEvent(count int) contracts.Event {
	return countEvent(contracts.CodeHeldNoticesLost, count)
}

func undeliveredEvent(count int) contracts.Event {
	return countEvent(contracts.CodeNoticesUndelivered, count)
}

func countEvent(code contracts.Code, count int) contracts.Event {
	return contracts.Event{T: eventwire.EventStatus, Notice: &contracts.Notice{Code: code, Args: []contracts.Arg{contracts.Count(count)}}}
}

func displaysOrApplies(event contracts.Event) bool {
	return event.Text != "" || event.Notice != nil || event.Project != ""
}

func lostTexts(event contracts.Event) int {
	if !displaysOrApplies(event) {
		return 0
	}
	if event.Notice == nil || (event.Notice.Code != contracts.CodeHeldNoticesLost && event.Notice.Code != contracts.CodeNoticesUndelivered) {
		return 1
	}
	for _, arg := range event.Notice.Args {
		if count, ok := arg.Value().(int); ok && arg.Kind() == contracts.ArgCount {
			return count
		}
	}
	return 1
}

func stateOnly(event contracts.Event) (contracts.Event, bool, error) {
	if event.T == eventwire.EventStatus {
		return contracts.Event{}, false, nil
	}
	event.Text = ""
	event.Notice = nil
	value, err := valueWithoutNotice(event)
	if err != nil {
		return contracts.Event{}, false, err
	}
	event.Value = value
	return event, true, nil
}

func valueWithoutNotice(event contracts.Event) (string, error) {
	switch event.T {
	case eventwire.EventCompactionDone:
		done, err := eventwire.DecodeCompactionDone(event.Value)
		if err != nil {
			return "", err
		}
		done.Notice = nil
		return protocol.EncodeCompactionDone(done)
	case eventwire.EventCompactionFailed:
		failure, err := eventwire.DecodeCompactionFailure(event.Value)
		if err != nil {
			return "", err
		}
		failure.Notice = nil
		return protocol.EncodeCompactionFailure(failure)
	}
	return event.Value, nil
}
