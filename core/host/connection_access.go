package host

import (
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	accessPickPrefix = "herrscher-access:"
	accessTool       = "access"
)

var errAccessSessionScope = localized.NewSentinel(clitext.HostFaultAccessSession, "herrscher: --session does not apply to an access question: answer it with allow, allow --always or deny")

func newConnectionAccess(messages *clitext.Messages, store *state.State, directory *connection.Directory, sessions *sessionTable, clock func() time.Time) *connection.Access {
	return connection.NewAccess(connection.AccessNeeds{
		Messages:  messages,
		Directory: directory,
		Rights:    connectionRights(store),
		Ledger:    store,
		Leases:    &sessions.relay,
		Desk:      accessDesk{store: store, sessions: sessions},
		Clock:     clock,
		NewID:     rand.Text,
	})
}

type accessDesk struct {
	store    *state.State
	sessions *sessionTable
}

func (d accessDesk) SessionOf(approvers []string) string {
	var chosen string
	var chosenAt time.Time
	for _, name := range d.sessions.openNames() {
		if !slices.Contains(approvers, d.store.PersonOfSession(name)) {
			continue
		}
		activeAt := d.sessions.lastActivity(name)
		if chosen == "" || activeAt.After(chosenAt) {
			chosen, chosenAt = name, activeAt
		}
	}
	return chosen
}

func (d accessDesk) Show(ctx context.Context, question *connection.Question) {
	if driver := d.sessions.lookup(question.Session); driver != nil {
		go driver.askAccess(context.WithoutCancel(ctx), question)
	}
}

func (d accessDesk) Close(question *connection.Question, answer connection.Answer) {
	if driver := d.sessions.approvalDriver(question.Session); driver != nil {
		driver.publishApproval([]contracts.Event{{T: eventwire.EventApprovalAnswered, Value: question.ID, Text: answer.String()}})
	}
}

func (s *sessionTable) openNames() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Sorted(maps.Keys(s.m))
}

func (s *sessionTable) lastActivity(name string) time.Time {
	if s.transcriptTs == nil {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, s.transcriptTs(name))
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func (d *sessionDriver) askAccess(ctx context.Context, question *connection.Question) {
	prompt := d.hostText(clitext.AccessPrompt, map[string]any{clitext.ParamPerson: question.Person, clitext.ParamConnection: question.Connection})
	hint := d.hostText(clitext.ApprovalHint, map[string]any{clitext.ParamCommand: "approve allow|deny " + question.ID, "Help": "approve --help"})
	events := []contracts.Event{
		{T: eventwire.EventApproval, Value: question.ID, Text: approvalview.DeadlineText(question.Expires)},
		{T: eventwire.EventApprovalSubject, Value: question.ID, Text: accessSubject(question)},
	}
	d.publishApproval(events)
	opts := accessChoices(question.ID)
	for _, room := range d.audience.Rooms(audience.Agreement) {
		d.announceApproval(ctx, room, nil, prompt, hint, opts)
	}
}

func accessSubject(question *connection.Question) string {
	return question.Connection + " " + question.Person
}

func accessChoices(questionID string) []contracts.Choice {
	answers := connection.Answers()
	choices := make([]contracts.Choice, 0, len(answers))
	for _, answer := range answers {
		choices = append(choices, contracts.Choice{Label: answer.String(), Value: accessPickPrefix + questionID + ":" + answer.String()})
	}
	return choices
}

func parseAccessPick(value string) (string, connection.Answer, bool) {
	rest, prefixed := strings.CutPrefix(value, accessPickPrefix)
	questionID, word, ok := strings.Cut(rest, ":")
	if !prefixed || !ok {
		return "", 0, false
	}
	answer, known := connection.AnswerNamed(word)
	return questionID, answer, known
}

func answerAccessPick(ctx context.Context, access *connection.Access, value string) error {
	questionID, answer, ok := parseAccessPick(value)
	if !ok {
		return errNoPendingChoice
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
		return errNoPendingChoice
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

func (h *hub) answersAccessQuestion(path []string, input contracts.Input) bool {
	questionID, answers := h.accessAnswerTarget(path, input)
	return answers && h.accessAsked(questionID)
}

func (h *hub) answeringLeaf(path []string) (contracts.Facts, bool) {
	facts, mounted := h.reg.Index().Mounted(path)
	return facts, mounted && facts.Answers
}

func (h *hub) accessAnswerTarget(path []string, input contracts.Input) (string, bool) {
	facts, answers := h.answeringLeaf(path)
	switch {
	case !answers:
		return "", false
	case declaresParam(facts, "value"):
		questionID, _, ok := parseAccessPick(input.Get("value"))
		return questionID, ok
	case declaresParam(facts, "always"):
		questionID, _, err := approvecmd.AllowOperands(input)
		return questionID, err == nil
	}
	return cli.FirstOperand(input.Get("id"), input.Rest), true
}

func accessPending(ctx context.Context, store *state.State, access *connection.Access, now time.Time) []approvecmd.Pending {
	questions := access.Pending(ctx, func(session string) bool { return listedForCaller(ctx, store, session) })
	entries := make([]approvecmd.Pending, 0, len(questions))
	for _, question := range questions {
		entries = append(entries, approvecmd.Pending{ID: question.ID, Session: question.Session, Tool: accessTool, Subject: accessSubject(question), Deadline: question.Expires, Age: now.Sub(question.Asked)})
	}
	return entries
}
