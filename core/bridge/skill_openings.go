package bridge

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// SkillOpening is one skill the session was provided and opened in a turn, in the version it was provided.
type SkillOpening struct {
	Time    time.Time
	Skill   string
	Version int
	Agent   string
	Turn    string
}

// SkillOpeningSink takes the skills a finished turn opened. The bridge calls it at most once per turn, and a failure never stops the turn.
type SkillOpeningSink interface {
	Record(ctx context.Context, openings []SkillOpening) error
}

const openingTimeout = 2 * time.Second

func observeToolCall(opened *openedSkills, call *contracts.ToolCall) {
	if call == nil {
		return
	}
	switch call.State {
	case contracts.ToolCallStarted:
		opened.started(call.ID, call.Skill)
	case contracts.ToolCallSucceeded:
		opened.succeeded(call.ID)
	case contracts.ToolCallFailed:
	}
}

func recordOpenings(ctx context.Context, aff affordances, event contracts.Event, opened *openedSkills) {
	sink := aff.openingSink()
	if sink == nil {
		return
	}
	openings := opened.openings(time.Now().UTC(), event.Agent, event.TurnID)
	if len(openings) == 0 {
		return
	}
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), openingTimeout)
	defer cancel()
	if err := sink.Record(recordCtx, openings); err != nil {
		aff.log.Warn("recording the skill openings reported an error; the turn goes on", "err", err)
	}
}

type openedSkills struct {
	provided map[string]int
	learned  map[string]string
	pending  map[string]string
	seen     map[string]bool
	opened   []SkillOpening
}

func newOpenedSkills(provided map[string]int, learned map[string]string) *openedSkills {
	return &openedSkills{provided: provided, learned: learned, pending: make(map[string]string), seen: make(map[string]bool)}
}

func (o *openedSkills) started(callID, skill string) {
	if skill != "" {
		o.pending[callID] = skill
	}
}

func (o *openedSkills) succeeded(callID string) {
	skill, ok := o.pending[callID]
	if !ok {
		return
	}
	delete(o.pending, callID)
	o.open(skill)
}

func (o *openedSkills) marked(names []string) {
	for _, name := range names {
		o.open(name)
	}
}

func (o *openedSkills) open(name string) {
	if version, provided := o.provided[name]; provided {
		o.record(name, version)
		return
	}
	if key, learned := o.learned[name]; learned {
		o.record(key, 0)
	}
}

func (o *openedSkills) record(skill string, version int) {
	if o.seen[skill] {
		return
	}
	o.seen[skill] = true
	o.opened = append(o.opened, SkillOpening{Skill: skill, Version: version})
}

func (o *openedSkills) openings(instant time.Time, agent, turn string) []SkillOpening {
	out := make([]SkillOpening, len(o.opened))
	for index, opening := range o.opened {
		opening.Time = instant
		opening.Agent = agent
		opening.Turn = turn
		out[index] = opening
	}
	return out
}
