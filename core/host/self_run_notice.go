package host

import (
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
)

func (d *frontDoor) announceSelfRun(admitted admission.Grant, runErr error) {
	subject := clippedSubject(admitted.Subject)
	if runErr == nil {
		d.announce(admitted.Session, selfRanNotice(admitted.Means, subject))
		return
	}
	if admitted.Restarts && d.store != nil {
		if err := d.store.ForgetRestartResume(admitted.Session); err != nil {
			slog.Warn("self restart: the resume of a failed restart was not dropped", "session", admitted.Session, "err", err)
		}
	}
	d.announce(admitted.Session, selfFailedNotice(admitted.Means, subject, runErr.Error()))
}

func selfRanNotice(means admission.Means, subject string) contracts.Notice {
	return contracts.Notice{Code: selfRanCode(means), Args: []contracts.Arg{contracts.Text(clitext.ParamSubject, subject)}}
}

func selfFailedNotice(means admission.Means, subject, detail string) contracts.Notice {
	return contracts.Notice{Code: selfFailedCode(means), Args: []contracts.Arg{contracts.Text(clitext.ParamSubject, subject), contracts.Text(clitext.ParamDetail, detail)}}
}

func selfRanCode(means admission.Means) contracts.Code {
	switch means {
	case admission.Asked:
		return contracts.CodeSelfToolsRanAsked
	case admission.Steward:
		return contracts.CodeSelfToolsRanSteward
	case admission.Direct:
	}
	return contracts.CodeSelfToolsRanDirect
}

func selfFailedCode(means admission.Means) contracts.Code {
	switch means {
	case admission.Asked:
		return contracts.CodeSelfToolsFailedAsked
	case admission.Steward:
		return contracts.CodeSelfToolsFailedSteward
	case admission.Direct:
	}
	return contracts.CodeSelfToolsFailedDirect
}
