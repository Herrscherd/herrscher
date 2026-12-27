package host

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalprompt"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
	"github.com/Herrscherd/herrscher/core/localized"
)

const accessTool = "access"

var errAccessSessionScope = localized.NewSentinel(clitext.HostFaultAccessSession, "herrscher: --session does not apply to an access question: answer it with allow, allow --always or deny")

func newConnectionAccess(messages *clitext.Messages, store *state.State, directory *connection.Directory, sessions *sessionTable, activeAt func(session string) time.Time, clock func() time.Time) *connection.Access {
	return connection.NewAccess(connection.AccessNeeds{
		Messages:  messages,
		Directory: directory,
		Rights:    connectionview.Rights(store),
		Ledger:    store,
		Leases:    &sessions.relay,
		Desk:      accessDesk{store: store, sessions: sessions, activeAt: activeAt},
		Clock:     clock,
		NewID:     rand.Text,
	})
}

type accessDesk struct {
	store    *state.State
	sessions *sessionTable
	activeAt func(session string) time.Time
}

func (d accessDesk) SessionOf(approvers []string) string {
	var chosen string
	var chosenAt time.Time
	for _, name := range d.sessions.Names() {
		if !slices.Contains(approvers, d.store.PersonOfSession(name)) {
			continue
		}
		activeAt := d.activeAt(name)
		if chosen == "" || activeAt.After(chosenAt) {
			chosen, chosenAt = name, activeAt
		}
	}
	return chosen
}

func (d accessDesk) Show(ctx context.Context, question *connection.Question) {
	if driver := d.sessions.Lookup(question.Session); driver != nil {
		go askAccess(context.WithoutCancel(ctx), driver, question)
	}
}

func (d accessDesk) Close(question *connection.Question, answer connection.Answer) {
	if driver := d.sessions.Asking(question.Session); driver != nil {
		prompterOf(driver).Publish(contracts.Event{T: eventwire.EventApprovalAnswered, Value: question.ID, Text: answer.String()})
	}
}

func askAccess(ctx context.Context, session *live.Session, question *connection.Question) {
	prompt := session.Tongue.Text(clitext.AccessPrompt, map[string]any{clitext.ParamPerson: question.Person, clitext.ParamConnection: question.Connection})
	hint := session.Tongue.Text(clitext.ApprovalHint, map[string]any{clitext.ParamCommand: "approve allow|deny " + question.ID, "Help": "approve --help"})
	prompter := prompterOf(session)
	prompter.Publish(
		contracts.Event{T: eventwire.EventApproval, Value: question.ID, Text: approvalview.DeadlineText(question.Expires)},
		contracts.Event{T: eventwire.EventApprovalSubject, Value: question.ID, Text: accessSubject(question)},
	)
	prompter.Ask(ctx, approvalprompt.Question{Prompt: prompt, Hint: hint, Choices: connection.Choices(question.ID)})
}

func accessSubject(question *connection.Question) string {
	return question.Connection + " " + question.Person
}

func answerAccessPick(ctx context.Context, access *connection.Access, value string) error {
	questionID, answer, ok := connection.ParsePick(value)
	if !ok {
		return live.ErrNoPendingChoice
	}
	return answerAccess(ctx, access, questionID, answer)
}

func answerAccessFromApprove(ctx context.Context, access *connection.Access, questionID string, scope approvaldesk.Scope) error {
	answer, err := accessAnswerOf(scope)
	if err != nil {
		return err
	}
	return answerAccess(ctx, access, questionID, answer)
}

func answerAccess(ctx context.Context, access *connection.Access, questionID string, answer connection.Answer) error {
	err := access.Answer(ctx, questionID, answer)
	if errors.Is(err, connection.ErrNoQuestion) {
		return live.ErrNoPendingChoice
	}
	return err
}

func accessAnswerOf(scope approvaldesk.Scope) (connection.Answer, error) {
	switch scope {
	case approvaldesk.Once:
		return connection.AnswerOnce, nil
	case approvaldesk.Always:
		return connection.AnswerAlways, nil
	case approvaldesk.Refused:
		return connection.AnswerDeny, nil
	case approvaldesk.ForSession:
		return 0, errAccessSessionScope
	}
	return 0, errAccessSessionScope
}

type connectionQuestions struct {
	asked func(questionID string) bool
}

func (q connectionQuestions) Asked(questionID string) bool {
	return q.asked != nil && q.asked(questionID)
}

func (connectionQuestions) IsPick(value string) bool {
	return connection.IsPick(value)
}

func (connectionQuestions) Picked(value string) (string, bool) {
	questionID, _, ok := connection.ParsePick(value)
	return questionID, ok
}

func accessPending(ctx context.Context, store *state.State, access *connection.Access, now time.Time) []approvecmd.Pending {
	questions := access.Pending(ctx, func(session string) bool { return accessview.Of(store).Listed(ctx, session) })
	entries := make([]approvecmd.Pending, 0, len(questions))
	for _, question := range questions {
		entries = append(entries, approvecmd.Pending{ID: question.ID, Session: question.Session, Tool: accessTool, Subject: accessSubject(question), Deadline: question.Expires, Age: now.Sub(question.Asked)})
	}
	return entries
}
