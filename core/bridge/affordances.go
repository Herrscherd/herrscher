package bridge

import (
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/identity"
)

type affordances struct {
	log          *slog.Logger
	roster       contracts.RosterProvider
	caps         string
	selfTools    int
	user         identity.Identity
	outbox       outboundSettings
	approvals    *approvalChannel
	ledger       *contextLedger
	skillSess    *skillSession
	mcpCalls     MCPCallSink
	messages     *bridgeMessages
	skillErr     error
	memoryBudget func() (RecallSettings, error)
	stable       bool
	lastTurn     *turnSizes
	workdir      string
}

func (a affordances) recallBudget() (RecallSettings, error) {
	if a.memoryBudget == nil {
		return RecallSettings{}, nil
	}
	return a.memoryBudget()
}

func (a affordances) skillOpenings() *openedSkills {
	if a.skillSess == nil {
		return newOpenedSkills(nil, nil)
	}
	return newOpenedSkills(a.skillSess.provided, a.skillSess.learned)
}

func (a affordances) openingSink() SkillOpeningSink {
	if a.skillSess == nil {
		return nil
	}
	return a.skillSess.offered.Projection.Openings
}

func (a affordances) skillState() (SkillEngine, error) {
	if a.skillSess == nil {
		return nil, errSkillsOff
	}
	return a.skillSess.resolve()
}
