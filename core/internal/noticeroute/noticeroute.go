// Package noticeroute decides which event a notice belongs to and which gateway surfaces each event and approval question reaches.
package noticeroute

import (
	"maps"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Event is a family of notices the operator can route per surface.
type Event string

// The events, named as the routes show them.
const (
	Approval    Event = "approval"
	Turn        Event = "turn"
	Failure     Event = "failure"
	PullRequest Event = "pullRequest"
	Host        Event = "host"
	Quota       Event = "quota"
	Skill       Event = "skill"
)

// Ask says which surfaces receive the approval questions of a session.
type Ask string

// The values of Ask.
const (
	AskEverywhere Ask = "everywhere"
	AskActive     Ask = "active"
	AskApp        Ask = "app"
)

type group struct {
	event   Event
	codes   []contracts.Code
	appOnly bool
}

func groups() []group {
	return []group{
		{Approval, []contracts.Code{contracts.CodeApprovalReminder, contracts.CodeApprovalPickMalformed, contracts.CodeApprovalPickNotOwned, contracts.CodeRequestNotWaiting, contracts.CodeApproveAskUnauthenticated}, false},
		{Turn, []contracts.Code{contracts.CodeTurnInterrupted, contracts.CodeTurnTokenCeiling}, false},
		{Failure, []contracts.Code{contracts.CodeSessionLaunchFailed, contracts.CodeSessionPrepareFailed, contracts.CodeUnexpected, contracts.CodeSelfToolsFailedAsked, contracts.CodeSelfToolsFailedDirect, contracts.CodeSelfToolsFailedSteward}, false},
		{PullRequest, []contracts.Code{contracts.CodeSessionPRMerged, contracts.CodeSessionPRClosed, contracts.CodeSessionChecksRed}, false},
		{Host, []contracts.Code{contracts.CodeHostOffline, contracts.CodeDaemonRestartResumed, contracts.CodeHostKeyMismatch}, true},
		{Quota, []contracts.Code{contracts.CodeAccountNoQuota, contracts.CodeAccountFallback, contracts.CodeAccountTokenExhausted}, false},
		{Skill, []contracts.Code{contracts.CodeSkillPending, contracts.CodeSkillApproved, contracts.CodeSkillRevoked, contracts.CodeSkillRejected}, true},
	}
}

// Events lists every event, in the order the routes show them.
func Events() []Event {
	var events []Event
	for _, item := range groups() {
		events = append(events, item.event)
	}
	return events
}

// ReachesGateways reports whether the notices of event are shown in the conversations of gateways, false for those announced to the app only.
func ReachesGateways(event Event) bool {
	for _, item := range groups() {
		if item.event == event {
			return !item.appOnly
		}
	}
	return false
}

// Asks lists the values of the approval question setting.
func Asks() []Ask {
	return []Ask{AskEverywhere, AskActive, AskApp}
}

// ParseEvent returns the event named raw, and false when no event has that name.
func ParseEvent(raw string) (Event, bool) {
	event := Event(raw)
	return event, slices.Contains(Events(), event)
}

// ParseAsk returns the approval question setting named raw, and false when none has that name.
func ParseAsk(raw string) (Ask, bool) {
	ask := Ask(raw)
	return ask, slices.Contains(Asks(), ask)
}

// Of returns the event of notice, and false when the notice belongs to no event: such a notice always goes out.
func Of(notice contracts.Notice) (Event, bool) {
	for _, item := range groups() {
		if slices.Contains(item.codes, notice.Code) {
			return item.event, true
		}
	}
	return "", false
}

// Origin is the surface a message came from, and whether the message being answered is known at all.
type Origin struct {
	Surface string
	Known   bool
}

// Policy holds the routes: the surfaces each event is cut from, and the surfaces that approval questions reach.
type Policy struct {
	Ask Ask
	Off map[Event][]string
	Cut map[Place][]Stream
}

// Admits reports whether notice goes to surface under the routes.
func (p Policy) Admits(notice contracts.Notice, surface string) bool {
	event, known := Of(notice)
	return !known || p.AdmitsEvent(event, surface)
}

// AdmitsEvent reports whether surface receives the events of kind event.
func (p Policy) AdmitsEvent(event Event, surface string) bool {
	return !slices.Contains(p.Off[event], surface)
}

// AsksOn reports whether an approval question answered from origin reaches surface. An unknown origin under the active setting reaches every surface, so that a question is never lost.
func (p Policy) AsksOn(origin Origin, surface string) bool {
	if p.Ask == AskApp {
		return false
	}
	if p.Ask == AskActive && origin.Known {
		return origin.Surface == surface
	}
	return true
}

// Reaching returns the surfaces, among surfaces, that receive the events of kind event.
func (p Policy) Reaching(event Event, surfaces []string) []string {
	reaching := make([]string, 0, len(surfaces))
	if !ReachesGateways(event) {
		return reaching
	}
	for _, surface := range surfaces {
		if p.AdmitsEvent(event, surface) {
			reaching = append(reaching, surface)
		}
	}
	return reaching
}

// Delivery is a kind of notice a gateway surface receives, named as gateway list shows it.
type Delivery string

// The deliveries, in the order gateway list shows them.
const (
	DeliverMessages  Delivery = "messages"
	DeliverApprovals Delivery = "approvals"
	DeliverTurns     Delivery = "turns"
	DeliverCI        Delivery = "ci"
)

// Receives lists, in order, the deliveries surface gets under the routes. A switched-off gateway receives none.
func (p Policy) Receives(surface string, switchedOn bool) []Delivery {
	deliveries := []Delivery{}
	if !switchedOn {
		return deliveries
	}
	deliveries = append(deliveries, DeliverMessages)
	if p.Ask != AskApp {
		deliveries = append(deliveries, DeliverApprovals)
	}
	if p.AdmitsEvent(Turn, surface) {
		deliveries = append(deliveries, DeliverTurns)
	}
	if p.AdmitsEvent(PullRequest, surface) {
		deliveries = append(deliveries, DeliverCI)
	}
	return deliveries
}

// With returns the policy where surface receives, or does not receive, the events of kind event. The receiver is not changed.
func (p Policy) With(event Event, surface string, receives bool) Policy {
	off := maps.Clone(p.Off)
	if off == nil {
		off = make(map[Event][]string)
	}
	cut := slices.DeleteFunc(slices.Clone(off[event]), func(cut string) bool { return cut == surface })
	if !receives {
		cut = append(cut, surface)
	}
	if len(cut) == 0 {
		delete(off, event)
	} else {
		off[event] = cut
	}
	p.Off = off
	return p
}
