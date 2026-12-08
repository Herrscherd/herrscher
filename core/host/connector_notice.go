package host

import (
	"context"
	"log/slog"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	noticeConnectorNotice = "selftools.connector_notice"
	noticeTextParam       = "Text"
)

func (c *connectorHost) runNotifies(ctx context.Context, log *slog.Logger, notices *noticeSlot, sessions func() []string) {
	if c == nil {
		return
	}
	var running sync.WaitGroup
	for _, verbs := range c.families {
		running.Go(func() {
			verbs.service.RunNotifies(ctx,
				func(instance string, notice contracts.OperatorNotice) {
					if !verbs.deliverNotice(ctx, notices, sessions(), notice) {
						log.Warn("connector notice held back, no session reaches the operator", "family", verbs.family, "instance", instance, "key", notice.Key)
					}
				},
				func(instance string, err error) {
					log.Warn("connector notify failed", "family", verbs.family, "instance", instance, "err", err)
				})
		})
	}
	running.Wait()
}

func (v *connectorVerbs) deliverNotice(ctx context.Context, notices *noticeSlot, sessions []string, notice contracts.OperatorNotice) bool {
	session, reached := operatorSession(notices, sessions)
	if !reached {
		return false
	}
	text := v.pluginText(notices.languageOf(session))(notice.Key, notice.Params)
	notices.postToOperator(ctx, session, noticeConnectorNotice, map[string]any{noticeTextParam: text}, v.ledger)
	return true
}

func operatorSession(notices *noticeSlot, sessions []string) (string, bool) {
	for _, session := range sessions {
		if notices.reachesOperator(session) {
			return session, true
		}
	}
	return "", false
}
