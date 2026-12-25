package schedulecmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

func listing(messages *clitext.Messages, lang i18n.Language, rows []schedule.Schedule, now time.Time) string {
	if len(rows) == 0 {
		return messages.For(lang).Text(clitext.HostScheduleNone, nil)
	}
	var body strings.Builder
	for index := range rows {
		row := rows[index]
		fmt.Fprintf(&body, "%s\t%s\t%s\t%s\t%s\t%s\n",
			row.Name, targetOf(row), cadenceOf(messages, lang, row), statusOf(messages, lang, row), lastRunOf(messages, lang, row), nextWindowOf(messages, lang, row, now))
	}
	return strings.TrimRight(body.String(), "\n")
}

func statusOf(messages *clitext.Messages, lang i18n.Language, sched schedule.Schedule) string {
	var key clitext.Key = clitext.HostScheduleLive
	if sched.Paused {
		key = clitext.HostScheduleStatusPaused
	}
	return messages.For(lang).Text(key, nil)
}

func lastRunOf(messages *clitext.Messages, lang i18n.Language, sched schedule.Schedule) string {
	when := messages.For(lang).Text(clitext.HostScheduleNever, nil)
	if sched.LastRun != "" {
		when = sched.LastRun
	}
	return messages.For(lang).Text(clitext.HostScheduleLastRun, clitext.Params{clitext.ParamWhen: when})
}

func nextWindowOf(messages *clitext.Messages, lang i18n.Language, sched schedule.Schedule, now time.Time) string {
	text := messages.For(lang)
	switch {
	case sched.Paused:
		return text.Text(clitext.HostScheduleNextRun, clitext.Params{clitext.ParamWhen: "-"})
	case schedule.Due(sched, now):
		return text.Text(clitext.HostScheduleNextRun, clitext.Params{clitext.ParamWhen: text.Text(clitext.HostScheduleDue, nil)})
	}
	when, err := schedule.NextWindow(sched)
	if err != nil {
		return text.Text(clitext.HostScheduleNextRun, clitext.Params{clitext.ParamWhen: text.Text(clitext.HostScheduleUnknown, nil)})
	}
	return text.Text(clitext.HostScheduleNextRun, clitext.Params{clitext.ParamWhen: when.Format(time.RFC3339)})
}

func targetOf(definition schedule.Schedule) string {
	if definition.Session != "" {
		return "session:" + definition.Session
	}
	return "agent:" + definition.Agent
}

func cadenceOf(messages *clitext.Messages, lang i18n.Language, definition schedule.Schedule) string {
	text := messages.For(lang)
	if definition.Every != "" {
		return text.Text(clitext.HostScheduleEvery, clitext.Params{clitext.ParamEvery: definition.Every})
	}
	return text.Text(clitext.HostScheduleCron, clitext.Params{clitext.ParamCron: definition.Cron})
}
