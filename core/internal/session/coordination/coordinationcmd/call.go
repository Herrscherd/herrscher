package coordinationcmd

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
)

type call struct {
	Needs

	coordinator Coordinator
	from        string
	lang        i18n.Language
}

func (c call) tell(text string) string {
	c.Publish(c.from, contracts.Event{T: eventwire.EventStatus, Text: text})
	return text
}

func (c call) record(outcome contracts.CoordinationEvent) {
	c.Publish(c.from, contracts.Event{T: eventwire.EventStatus, Coordination: &outcome})
}

func (c call) routed(agent, session string) string {
	return c.Messages.Line(c.lang, clitext.CoordinationRouted, clitext.Params{clitext.ParamAgent: agent, clitext.ParamSession: session})
}

func (c call) refuse(key clitext.Key, cause error) string {
	refusal := c.Messages.For(c.lang).Text(key, nil)
	c.WarnRefused(c.from, refusal, cause)
	if left, isLeft := c.leftBehind(cause); isLeft {
		refusal = left
	}
	return c.tell(refusal)
}

func (c call) refusePartly(launched int, cause error) {
	partial := c.Messages.Line(c.lang, clitext.CoordinationFanoutPartial, clitext.Params{clitext.ParamCount: launched})
	c.WarnRefused(c.from, partial, cause)
	if left, isLeft := c.leftBehind(cause); isLeft {
		partial = c.Messages.Line(c.lang, clitext.CoordinationFanoutPartialOrphan, clitext.Params{clitext.ParamCount: launched, clitext.ParamNotice: left})
	}
	c.tell(partial)
}

func (c call) leftBehind(cause error) (string, bool) {
	if orphan, found := errors.AsType[*coordination.OrphanedSessionError](cause); found {
		return c.Messages.Line(c.lang, clitext.CoordinationOrphaned, clitext.Params{clitext.ParamName: orphan.Session}), true
	}
	if orphan, found := errors.AsType[*coordination.OrphanReportError](cause); found {
		return c.Messages.Line(c.lang, clitext.CoordinationOrphanReportRefused, clitext.Params{clitext.ParamName: orphan.Session}), true
	}
	return "", false
}
