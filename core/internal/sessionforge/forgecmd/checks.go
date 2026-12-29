package forgecmd

import (
	"context"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

const verbChecks = "checks"

type checkView struct {
	Name            string     `json:"name"`
	Status          string     `json:"status"`
	Conclusion      string     `json:"conclusion"`
	URL             string     `json:"url"`
	StartedAt       *time.Time `json:"startedAt,omitempty"`
	CompletedAt     *time.Time `json:"completedAt,omitempty"`
	DurationSeconds *int64     `json:"durationSeconds,omitempty"`
}

func (c commands) checks(name naming) command.LeafNode {
	return c.readPull(name(verbChecks), c.listChecks).Sessions(command.SessionAll)
}

func (c commands) listChecks(ctx context.Context, asked request) (contracts.Result, error) {
	checks, err := c.Desk.Checks(ctx, asked.session)
	if err != nil {
		return contracts.Result{}, err
	}
	views := make([]checkView, 0, len(checks.Items))
	for index := range checks.Items {
		views = append(views, viewOfCheck(checks.Items[index]))
	}
	return cli.Rendered(views, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.checksText(asked.language, checks)
	}), nil
}

func (c commands) checksText(language i18n.Language, checks sessionforge.Checks) (string, error) {
	if len(checks.Items) == 0 {
		return c.numbered(language, clitext.SessionPRChecksEmpty, checks.Number)
	}
	lines := make([]string, 0, len(checks.Items))
	for index := range checks.Items {
		word, err := c.checkWord(language, checks.Items[index])
		if err != nil {
			return "", err
		}
		line, err := c.say(language, clitext.SessionPRCheck, clitext.Params{
			clitext.ParamStatus: word,
			clitext.ParamName:   checks.Items[index].Name,
			clitext.ParamURL:    checks.Items[index].URL,
		})
		if err != nil {
			return "", err
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), nil
}

func viewOfCheck(check forge.Check) checkView {
	view := checkView{
		Name:        check.Name,
		Status:      check.Status.String(),
		URL:         check.URL,
		StartedAt:   instantOrNil(check.StartedAt),
		CompletedAt: instantOrNil(check.CompletedAt),
	}
	if conclusion, done := check.Concluded(); done {
		view.Conclusion = conclusion.String()
	}
	if duration, known := check.Duration(); known {
		seconds := int64(duration / time.Second)
		view.DurationSeconds = &seconds
	}
	return view
}

func instantOrNil(instant time.Time) *time.Time {
	if instant.IsZero() {
		return nil
	}
	return &instant
}
