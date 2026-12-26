package host

import (
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/approval/riskmodel"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
)

func newApprovals(messages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, sessions *sessionTable, tree approval.Tree) *approvaldesk.Desk {
	return approvaldesk.New(approvalNeeds(messages, lang, warn, store, sessions, tree))
}

func approvalNeeds(messages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, sessions *sessionTable, tree approval.Tree) approvaldesk.Needs {
	return approvaldesk.Needs{
		Sessions:      approvalSessions{sessions: sessions},
		Rules:         ruleBookOf(store),
		Ledger:        store,
		Judge:         newRiskRater(messages).Rate,
		Tree:          tree,
		Hides:         approvalview.Hides,
		ReminderAfter: func() time.Duration { return store.Notifications().Remind },
		Report:        approvalTroubleReporter(messages, lang, warn),
		Now:           time.Now,
		NewID:         rand.Text,
	}
}

func approvalTroubleReporter(messages *clitext.Messages, lang languageSource, warn io.Writer) func(approvaldesk.Trouble) {
	return func(trouble approvaldesk.Trouble) {
		obs.LogWriteFailure(fmt.Fprintln(warnsink.Writer(warn), approvalview.TroubleText(messages, lang(), trouble)))
	}
}

func newRiskRater(messages *clitext.Messages) *riskmodel.Rater {
	return riskmodel.New(riskmodel.Needs{Messages: messages, Backends: contracts.Default.Backends, Getenv: os.Getenv})
}

func newConsent(messages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, agents *agent.Store, desk *approvaldesk.Desk) *consent.Broker {
	return consent.New(consent.Needs{
		Messages: messages,
		Language: lang,
		Desk:     desk,
		PostureOf: func(session string) consent.Posture {
			policy, mode := sessionPolicy(messages, lang, warn, store, agents, session)
			return consent.Posture{Policy: policy, Mode: mode, Person: store.PersonOfSession(session), Wait: store.ApprovalWait()}
		},
	})
}

func waitingSessions(approvals *approvaldesk.Desk) func() map[string]bool {
	return func() map[string]bool {
		pending := approvals.Waiting()
		waiting := make(map[string]bool, len(pending))
		for idx := range pending {
			waiting[pending[idx].Session] = true
		}
		return waiting
	}
}
