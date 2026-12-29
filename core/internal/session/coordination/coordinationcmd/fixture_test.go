package coordinationcmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

const (
	family = "session"

	spawnLimit  = 40 * time.Minute
	answerLimit = 7 * time.Minute
)

func TestMain(m *testing.M) {
	os.Exit(gitenvtest.RunMain(m))
}

type askedCoordinator struct {
	refusal  error
	launched []string

	asked     []string
	approvals string
	remaining time.Duration
}

func spelled(request any) string {
	return fmt.Sprintf("%+v", request)
}

func (c *askedCoordinator) note(ctx context.Context, request any) {
	c.asked = append(c.asked, spelled(request))
	if deadline, bounded := ctx.Deadline(); bounded {
		c.remaining = time.Until(deadline)
	}
}

func (c *askedCoordinator) DelegateWithPosture(ctx context.Context, req gateway.DelegateRequest, approvals string) (string, error) {
	c.note(ctx, req)
	c.approvals = approvals
	return "lead-scripter", c.refusal
}

func (c *askedCoordinator) FanOut(ctx context.Context, req gateway.FanOutRequest) ([]string, error) {
	c.note(ctx, req)
	return c.launched, c.refusal
}

func (c *askedCoordinator) Route(ctx context.Context, req gateway.RouteRequest) (string, string, error) {
	c.note(ctx, req)
	return "netter", "lead-netter", c.refusal
}

func (c *askedCoordinator) Seal(ctx context.Context, req gateway.SealRequest) (string, error) {
	c.note(ctx, req)
	return req.FromSession, c.refusal
}

func (c *askedCoordinator) Merge(ctx context.Context, req gateway.MergeRequest) (string, error) {
	c.note(ctx, req)
	return "lead", c.refusal
}

func (c *askedCoordinator) Report(ctx context.Context, req gateway.ReportRequest) (string, error) {
	c.note(ctx, req)
	return "lead", c.refusal
}

func (c *askedCoordinator) Handoff(ctx context.Context, req gateway.HandoffRequest) (string, error) {
	c.note(ctx, req)
	return "lead-scripter", c.refusal
}

type warned struct {
	session string
	refusal string
	cause   error
}

type desk struct {
	reg       *cli.Registry
	published []contracts.Event
	warnings  []warned
	lang      i18n.Language
}

func newDesk(t *testing.T, lang i18n.Language, change func(*Needs)) *desk {
	t.Helper()
	messages := clitext.NewMessages()
	d := &desk{reg: cli.NewRegistry(messages), lang: lang}
	needs := Needs{
		Messages:    messages,
		Coordinator: func() (Coordinator, error) { return &askedCoordinator{}, nil },
		Language:    func(string) i18n.Language { return lang },
		Publish:     func(_ string, event contracts.Event) { d.published = append(d.published, event) },
		WarnRefused: func(session, refusal string, cause error) {
			d.warnings = append(d.warnings, warned{session, refusal, cause})
		},
		CheckApprovals: func(string) error { return nil },
		SpawnLimit:     spawnLimit,
		AnswerLimit:    answerLimit,
	}
	change(&needs)
	var failures []error
	name := func(text string) command.Name { return cli.TreeName(text, &failures) }
	mounted := command.Family(name(family), contracts.RoleOperator, Commands(name, needs)...)
	if err := errors.Join(append(failures, d.reg.MountNative(mounted))...); err != nil {
		t.Fatal(err)
	}
	return d
}

func deskOf(t *testing.T, lang i18n.Language, coordinator Coordinator) *desk {
	t.Helper()
	return newDesk(t, lang, func(needs *Needs) {
		needs.Coordinator = func() (Coordinator, error) { return coordinator, nil }
	})
}

func (d *desk) run(ctx context.Context, asked verbCall) (string, error) {
	result, err := d.reg.Run(ctx, []string{family, asked.verb}, asked.input)
	if err != nil {
		return "", err
	}
	return cli.Render(clitext.NewMessages(), result, nil, false, d.lang)
}

func (d *desk) firstStatus() string {
	for index := range d.published {
		if eventview.Of(d.published[index]).Text != "" {
			return eventview.Of(d.published[index]).Text
		}
	}
	return ""
}

func fromLead(t *testing.T) context.Context {
	t.Helper()
	return authz.WithPrincipal(t.Context(), authz.SessionPrincipal("lead"))
}

type verbCall struct {
	verb  string
	input command.Input
}

func ask(verb string, args map[string]string, rest ...string) verbCall {
	return verbCall{verb: verb, input: command.Input{Args: args, Rest: rest}}
}

func delegation() verbCall {
	return ask(verbDelegate, map[string]string{paramAgent: "scripter", paramTask: "read"})
}

func fanOut() verbCall {
	return ask(verbFanout, map[string]string{paramAgent: "scripter"}, "module A", "module B")
}

func routing() verbCall {
	return ask(verbRoute, map[string]string{paramTask: "read"})
}

func sealing() verbCall {
	return ask(verbSeal, map[string]string{paramExpected: "3"})
}

func merging() verbCall {
	return ask(verbMerge, map[string]string{paramWorker: "w"})
}

func reporting() verbCall {
	return ask(verbDone, map[string]string{paramSummary: "done"})
}

func relaying() verbCall {
	return ask(verbRelay, map[string]string{paramAgent: "scripter", paramTask: "read"})
}

func everyVerb() []verbCall {
	return []verbCall{delegation(), fanOut(), routing(), sealing(), merging(), reporting(), relaying()}
}

func status(text string) contracts.Event {
	return contracts.Event{Body: contracts.StatusTextEvent{Text: text}}
}

func outcome(event contracts.CoordinationEvent) contracts.Event {
	return contracts.Event{Body: contracts.StatusCoordinationEvent{Coordination: event}}
}

func eventsJSON(t *testing.T, events []contracts.Event) string {
	t.Helper()
	if len(events) == 0 {
		return "[]"
	}
	raw, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
